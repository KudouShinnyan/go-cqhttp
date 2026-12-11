// Package satori 在现有动作分发与事件流之上提供 Satori v1 编解码。
package satori

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"

	"github.com/KudouShinnyan/go-cqhttp/coolq"
	"github.com/KudouShinnyan/go-cqhttp/global"
	"github.com/KudouShinnyan/go-cqhttp/internal/msg"
	"github.com/KudouShinnyan/go-cqhttp/modules/api"
	"github.com/KudouShinnyan/go-cqhttp/pkg/onebot"
)

// Satori v1 信令 Opcode。
const (
	OpEvent    = 0
	OpPing     = 1
	OpPong     = 2
	OpIdentify = 3
	OpReady    = 4
)

type Signal struct {
	Op   int `json:"op"`
	Body any `json:"body,omitempty"`
}

type User struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

type Guild struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

type Channel struct {
	ID   string `json:"id"`
	Type int    `json:"type"`
	Name string `json:"name,omitempty"`
}

type Message struct {
	ID        string   `json:"id"`
	Content   string   `json:"content,omitempty"`
	Channel   *Channel `json:"channel,omitempty"`
	Guild     *Guild   `json:"guild,omitempty"`
	User      *User    `json:"user,omitempty"`
	CreatedAt int64    `json:"created_at,omitempty"`
}

type Login struct {
	Platform string   `json:"platform"`
	SelfID   string   `json:"self_id"`
	User     *User    `json:"user,omitempty"`
	Status   int      `json:"status"`
	Features []string `json:"features,omitempty"`
}

type Event struct {
	SN         int64    `json:"sn"`
	Type       string   `json:"type"`
	Timestamp  int64    `json:"timestamp"`
	Login      Login    `json:"login"`
	Channel    *Channel `json:"channel,omitempty"`
	Guild      *Guild   `json:"guild,omitempty"`
	Message    *Message `json:"message,omitempty"`
	User       *User    `json:"user,omitempty"`
	NativeType string   `json:"_type,omitempty"`
}

var supportedMethods = []string{
	"login.get", "message.create", "message.get", "message.delete",
	"channel.get", "channel.list", "guild.get", "guild.list",
	"guild.member.get", "guild.member.list", "guild.member.kick",
	"user.get", "friend.list",
}

type Adapter struct {
	Bot    *coolq.CQBot
	Caller *api.Caller
}

func NewAdapter(bot *coolq.CQBot) *Adapter {
	return &Adapter{Bot: bot, Caller: api.NewCaller(bot)}
}

func (a *Adapter) LoginInfo() Login {
	status := 0
	if a.Bot.Client.Online.Load() {
		status = 1
	}
	id := fmt.Sprint(a.Bot.Client.Uin)
	return Login{
		Platform: "qq", SelfID: id, Status: status,
		User: &User{ID: id, Name: a.Bot.Client.Nickname}, Features: supportedMethods,
	}
}

func ParseChannel(id string) (string, int64) {
	for _, prefix := range []string{"private:", "group:"} {
		if strings.HasPrefix(id, prefix) {
			n, _ := strconv.ParseInt(strings.TrimPrefix(id, prefix), 10, 64)
			return strings.TrimSuffix(prefix, ":"), n
		}
	}
	n, _ := strconv.ParseInt(id, 10, 64)
	return "group", n
}

func ChannelID(kind string, target int64) string {
	return kind + ":" + strconv.FormatInt(target, 10)
}

// Satori 元素串没有现成解析器，这一条正则只负责切出 <at/> 与 <img/>。
var satoriElem = regexp.MustCompile(`<(at|img)\s+(?:id|src)="([^"]+)"\s*/>`)

func FromCQ(raw string) string {
	return toContent(msg.ParseString(raw))
}

func satoriContent(m gjson.Result) string {
	if m.Type == gjson.String {
		return FromCQ(m.Str)
	}
	return toContent(msg.ParseObject(m))
}

func toContent(elems []msg.Element) string {
	var b strings.Builder
	for i := range elems {
		e := &elems[i]
		switch e.Type {
		case "text":
			b.WriteString(e.Get("text"))
		case "at":
			b.WriteString(`<at id="` + e.Get("qq") + `"/>`)
		case "image":
			b.WriteString(`<img src="` + e.Get("file") + `"/>`)
		}
	}
	return b.String()
}

func toElements(content string) []msg.Element {
	var elems []msg.Element
	last := 0
	for _, m := range satoriElem.FindAllStringSubmatchIndex(content, -1) {
		if m[0] > last {
			elems = append(elems, textElem(content[last:m[0]]))
		}
		typ, key := "at", "qq"
		if content[m[2]:m[3]] == "img" {
			typ, key = "image", "file"
		}
		elems = append(elems, msg.Element{Type: typ, Data: []msg.Pair{{K: key, V: content[m[4]:m[5]]}}})
		last = m[1]
	}
	if last < len(content) {
		elems = append(elems, textElem(content[last:]))
	}
	return elems
}

func textElem(s string) msg.Element {
	return msg.Element{Type: "text", Data: []msg.Pair{{K: "text", V: s}}}
}

func params(m map[string]any) gjson.Result {
	b, _ := json.Marshal(m)
	return gjson.ParseBytes(b)
}

func obj(k string, v any) map[string]any {
	return map[string]any{k: v}
}

func okOf(resp global.MSG) bool {
	r, ok := resp["retcode"].(int)
	return ok && r == 0
}

func dataOf(resp global.MSG) any {
	return resp["data"]
}

func errBody(resp global.MSG) map[string]any {
	return map[string]any{"error": fmt.Sprint(resp["message"])}
}

func (a *Adapter) call(action string, args map[string]any, failStatus int) (int, any) {
	resp := a.Caller.Call(action, onebot.V11, params(args))
	if !okOf(resp) {
		return failStatus, errBody(resp)
	}
	return 200, dataOf(resp)
}

func (a *Adapter) createMessage(p gjson.Result) (int, any) {
	kind, target := ParseChannel(p.Get("channel_id").String())
	content := p.Get("content").String()
	action, key := "send_group_msg", "group_id"
	if kind == "private" {
		action, key = "send_private_msg", "user_id"
	}
	resp := a.Caller.Call(action, onebot.V11, params(map[string]any{
		key: target, "message": toElements(content), "auto_escape": false,
	}))
	if !okOf(resp) {
		return 500, errBody(resp)
	}
	m := Message{Content: content, Channel: &Channel{ID: ChannelID(kind, target)}}
	if d, ok := dataOf(resp).(map[string]any); ok {
		m.ID = fmt.Sprint(d["message_id"])
	}
	return 200, []any{m}
}

func (a *Adapter) getMessage(p gjson.Result) (int, any) {
	id := p.Get("message_id").String()
	resp := a.Caller.Call("get_msg", onebot.V11, params(obj("message_id", p.Get("message_id").Int())))
	if !okOf(resp) {
		return 404, errBody(resp)
	}
	b, _ := json.Marshal(dataOf(resp))
	j := gjson.ParseBytes(b)
	m := Message{ID: id, Content: satoriContent(j.Get("message")), CreatedAt: j.Get("time").Int() * 1000}
	if ch := p.Get("channel_id"); ch.Exists() {
		m.Channel = &Channel{ID: ch.String()}
	}
	return 200, m
}

func (a *Adapter) Call(method string, p gjson.Result) (int, any) {
	switch method {
	case "login.get":
		return 200, a.LoginInfo()
	case "message.create":
		return a.createMessage(p)
	case "message.get":
		return a.getMessage(p)
	case "message.delete":
		return a.call("delete_msg", obj("message_id", p.Get("message_id").Int()), 500)
	case "channel.get":
		kind, target := ParseChannel(p.Get("channel_id").String())
		if kind == "private" {
			return a.call("get_stranger_info", obj("user_id", target), 404)
		}
		return a.call("get_group_info", obj("group_id", target), 404)
	case "channel.list", "guild.list":
		return a.call("get_group_list", nil, 500)
	case "guild.get":
		return a.call("get_group_info", obj("group_id", p.Get("guild_id").Int()), 404)
	case "guild.member.list":
		return a.call("get_group_member_list", obj("group_id", p.Get("guild_id").Int()), 500)
	case "guild.member.get":
		return a.call("get_group_member_info", map[string]any{
			"group_id": p.Get("guild_id").Int(), "user_id": p.Get("user_id").Int(),
		}, 404)
	case "guild.member.kick":
		return a.call("set_group_kick", map[string]any{
			"group_id": p.Get("guild_id").Int(), "user_id": p.Get("user_id").Int(),
		}, 500)
	case "user.get":
		return a.call("get_stranger_info", obj("user_id", p.Get("user_id").Int()), 404)
	case "friend.list":
		return a.call("get_friend_list", nil, 500)
	default:
		return 404, map[string]any{"error": "API not found: " + method}
	}
}

var noticeType = map[string]string{
	"group_increase": "guild-member-added", "group_decrease": "guild-member-removed",
	"group_admin": "guild-member-updated", "group_ban": "guild-member-updated",
	"friend_add": "friend-added", "group_recall": "message-deleted",
	"friend_recall": "message-deleted",
}

func (a *Adapter) ConvertEvent(v11 []byte, sn int64) (Event, error) {
	j := gjson.ParseBytes(v11)
	if !j.IsObject() {
		return Event{}, fmt.Errorf("invalid v11 event")
	}
	e := Event{SN: sn, Timestamp: j.Get("time").Int() * 1000, Login: a.LoginInfo()}
	switch j.Get("post_type").Str {
	case "message":
		e.Type = "message-created"
		uid, gid := j.Get("user_id").Int(), j.Get("group_id").Int()
		kind, target := "private", uid
		if j.Get("message_type").Str == "group" {
			kind, target = "group", gid
			e.Guild = &Guild{ID: strconv.FormatInt(gid, 10)}
		}
		e.Channel = &Channel{ID: ChannelID(kind, target)}
		e.User = &User{ID: strconv.FormatInt(uid, 10), Name: j.Get("sender.nickname").Str}
		e.Message = &Message{
			ID:      strconv.FormatInt(j.Get("message_id").Int(), 10),
			Content: satoriContent(j.Get("message")), Channel: e.Channel, User: e.User,
			CreatedAt: e.Timestamp,
		}
	case "notice":
		t := j.Get("notice_type").Str
		if mapped, ok := noticeType[t]; ok {
			e.Type = mapped
		} else {
			e.Type = "internal"
			e.NativeType = "notice." + t
		}
		if gid := j.Get("group_id").Int(); gid != 0 {
			e.Guild = &Guild{ID: strconv.FormatInt(gid, 10)}
			e.Channel = &Channel{ID: ChannelID("group", gid)}
		}
		if uid := j.Get("user_id").Int(); uid != 0 {
			e.User = &User{ID: strconv.FormatInt(uid, 10)}
		}
	case "request":
		if j.Get("request_type").Str == "friend" {
			e.Type = "friend-request"
		} else {
			e.Type = "guild-member-request"
		}
	case "meta_event":
		e.Type = "login-added"
	default:
		e.Type = j.Get("post_type").Str
	}
	return e, nil
}
