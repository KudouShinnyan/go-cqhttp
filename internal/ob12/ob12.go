// Package ob12 在现有 V11 动作分发之上提供 OneBot 12 的编解码与格式转换。
package ob12

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/tidwall/gjson"
	"github.com/vmihailenco/msgpack/v5"

	"github.com/KudouShinnyan/go-cqhttp/coolq"
	"github.com/KudouShinnyan/go-cqhttp/global"
	"github.com/KudouShinnyan/go-cqhttp/internal/base"
	"github.com/KudouShinnyan/go-cqhttp/internal/msg"
	"github.com/KudouShinnyan/go-cqhttp/modules/api"
	"github.com/KudouShinnyan/go-cqhttp/pkg/onebot"
)

type Action struct {
	Action string
	Params gjson.Result
	Echo   any
}

func IsMsgPack(contentType string) bool {
	return strings.Contains(strings.ToLower(contentType), "msgpack")
}

func DecodeAction(body []byte, contentType string) (Action, error) {
	raw := body
	if IsMsgPack(contentType) {
		var v any
		if err := msgpack.Unmarshal(body, &v); err != nil {
			return Action{}, err
		}
		b, err := json.Marshal(normalize(v))
		if err != nil {
			return Action{}, err
		}
		raw = b
	}
	if len(raw) == 0 || !gjson.ValidBytes(raw) || raw[0] != '{' {
		return Action{}, errors.New("invalid action request")
	}
	j := gjson.ParseBytes(raw)
	name := strings.TrimSuffix(j.Get("action").Str, "_async")
	if name == "" {
		return Action{}, errors.New("missing action")
	}
	a := Action{Action: name, Params: j.Get("params")}
	if e := j.Get("echo"); e.Exists() && e.String() != "" {
		a.Echo = e.Value()
	}
	return a, nil
}

func EncodeResponse(resp map[string]any, contentType string) ([]byte, string, error) {
	if IsMsgPack(contentType) {
		b, err := msgpack.Marshal(resp)
		return b, "application/msgpack", err
	}
	b, err := json.Marshal(resp)
	return b, "application/json; charset=utf-8", err
}

// normalize 递归把 MessagePack 的 map[any]any 转成 JSON 兼容类型。
func normalize(v any) any {
	switch x := v.(type) {
	case map[any]any:
		m := make(map[string]any, len(x))
		for k, val := range x {
			m[fmt.Sprint(k)] = normalize(val)
		}
		return m
	case map[string]any:
		for k, val := range x {
			x[k] = normalize(val)
		}
		return x
	case []any:
		for i := range x {
			x[i] = normalize(x[i])
		}
		return x
	default:
		return v
	}
}

// actionMap 把 OneBot 12 标准动作名映射到现有动作名。
var actionMap = map[string]string{
	"get_self_info":           "get_login_info",
	"get_user_info":           "get_stranger_info",
	"get_friend_list":         "get_friend_list",
	"get_group_info":          "get_group_info",
	"get_group_list":          "get_group_list",
	"get_group_member_info":   "get_group_member_info",
	"get_group_member_list":   "get_group_member_list",
	"get_guild_info":          "get_group_info",
	"get_guild_list":          "get_group_list",
	"get_guild_member_info":   "get_group_member_info",
	"get_guild_member_list":   "get_group_member_list",
	"delete_message":          "delete_msg",
	"get_message":             "get_msg",
	"set_group_name":          "set_group_name",
	"set_guild_name":          "set_group_name",
	"leave_group":             "set_group_leave",
	"leave_guild":             "set_group_leave",
	"kick_group_member":       "set_group_kick",
	"ban_group_member":        "set_group_ban",
	"set_group_special_title": "set_group_special_title",
	"get_forward_msg":         "get_forward_msg",
}

// idKeys 是 V12 用字符串、V11 用整数表示的字段。
var idKeys = map[string]bool{
	"user_id": true, "group_id": true, "guild_id": true, "message_id": true,
	"operator_id": true, "target_id": true, "notice_id": true,
	"folder_id": true, "file_id": true,
}

// idParams 在取值时把字符串 ID 转成数字，避免整包 JSON 往返。
type idParams struct {
	gjson.Result
}

func (p idParams) Get(k string) gjson.Result {
	r := p.Result.Get(k)
	if idKeys[k] && r.Type == gjson.String {
		if n, err := strconv.ParseInt(r.Str, 10, 64); err == nil {
			return gjson.Parse(strconv.FormatInt(n, 10))
		}
	}
	return r
}

type Adapter struct {
	Caller *api.Caller
	Bot    *coolq.CQBot
}

func NewAdapter(bot *coolq.CQBot) *Adapter {
	return &Adapter{Caller: api.NewCaller(bot), Bot: bot}
}

func (a *Adapter) Execute(req Action) map[string]any {
	return a.ExecuteWith(req, a.Caller)
}

// ExecuteWith 复用调用方已装配中间件的 Caller。
func (a *Adapter) ExecuteWith(req Action, caller *api.Caller) map[string]any {
	return normalizeResponse(a.dispatch(req, caller), req.Echo)
}

func (a *Adapter) dispatch(req Action, caller *api.Caller) global.MSG {
	switch req.Action {
	case "get_supported_actions":
		return coolq.OK(a.SupportedActions())
	case "get_status":
		online := a.Bot.Client.Online.Load()
		return coolq.OK(global.MSG{
			"good": online,
			"bots": []any{global.MSG{"self": selfObj(a.Bot.Client.Uin), "online": online}},
		})
	case "get_version":
		return coolq.OK(global.MSG{
			"impl": "go_cqhttp", "platform": "qq", "version": base.Version, "onebot_version": 12,
		})
	case "get_latest_events":
		return coolq.OK([]any{})
	}
	if v11, ok := actionMap[req.Action]; ok {
		return caller.Call(v11, onebot.V11, idParams{req.Params})
	}
	return caller.Call(req.Action, onebot.V12, req.Params)
}

// SupportedActions 只列真实可调的动作：元动作、标准名映射、以及 V12 路由表。
func (a *Adapter) SupportedActions() []string {
	seen := make(map[string]bool)
	var out []string
	for _, s := range append([]string{
		"get_supported_actions", "get_status", "get_version", "get_latest_events",
	}, onebot.V12.SupportedActions...) {
		if !seen[s] {
			out = append(out, s)
			seen[s] = true
		}
	}
	for k := range actionMap {
		if !seen[k] {
			out = append(out, k)
			seen[k] = true
		}
	}
	return out
}

func normalizeResponse(resp global.MSG, echo any) map[string]any {
	out := map[string]any{"status": "ok", "retcode": int64(0), "data": nil, "message": ""}
	if s, ok := resp["status"].(string); ok {
		out["status"] = s
	}
	if r, ok := resp["retcode"].(int); ok {
		out["retcode"] = retcode(r)
	}
	if d, ok := resp["data"]; ok {
		out["data"] = d
	}
	if m, ok := resp["message"].(string); ok && m != "" {
		out["message"] = m
	}
	if echo != nil {
		out["echo"] = echo
	}
	return out
}

func retcode(r int) int64 {
	switch {
	case r == 0:
		return 0
	case r == 404, r == 1404:
		return 10002
	case r >= 10000 && r < 40000:
		return int64(r)
	default:
		return 20001
	}
}

func FailedResponse(retcode int64, message string, echo any) map[string]any {
	out := map[string]any{"status": "failed", "retcode": retcode, "data": nil, "message": message}
	if echo != nil {
		out["echo"] = echo
	}
	return out
}

func convertMessage(m gjson.Result) any {
	if m.Type == gjson.String {
		elems := msg.ParseString(m.Str)
		out := make([]any, 0, len(elems))
		for i := range elems {
			out = append(out, &elems[i])
		}
		return out
	}
	if m.IsArray() {
		return m.Value()
	}
	return []any{}
}

var eventSeq atomic.Uint64

func selfObj(selfID int64) map[string]any {
	return map[string]any{"platform": "qq", "user_id": fmt.Sprint(selfID)}
}

// ConvertEvent 按 V12 字段白名单构造事件，不带入 V11 专有字段。
func ConvertEvent(v11 []byte, selfID int64) (map[string]any, error) {
	j := gjson.ParseBytes(v11)
	if !j.IsObject() {
		return nil, errors.New("invalid v11 event")
	}
	typ := j.Get("post_type").Str
	ts := j.Get("time").Int()
	out := map[string]any{
		"id":          fmt.Sprintf("%d-%d", ts, eventSeq.Add(1)),
		"time":        float64(ts),
		"type":        typ,
		"detail_type": j.Get(typ + "_type").Str,
		"self":        selfObj(selfID),
		"platform":    "qq",
	}
	if s := j.Get("sub_type"); s.Exists() {
		out["sub_type"] = s.Str
	}
	for _, k := range []string{"user_id", "group_id", "message_id", "operator_id", "target_id"} {
		if v := j.Get(k); v.Exists() && v.Int() != 0 {
			out[k] = fmt.Sprint(v.Int())
		}
	}
	if typ == "message" {
		out["message"] = convertMessage(j.Get("message"))
	}
	if typ == "meta_event" {
		out["type"] = "meta"
	}
	return out, nil
}

func ConnectEvent(selfID int64) map[string]any {
	return metaEvent(selfID, "connect", map[string]any{
		"version": map[string]any{"impl": "go_cqhttp", "version": base.Version, "onebot_version": 12},
	})
}

func HeartbeatEvent(selfID int64, interval int64) map[string]any {
	return metaEvent(selfID, "heartbeat", map[string]any{"interval": interval})
}

func StatusUpdateEvent(selfID int64, good bool) map[string]any {
	return metaEvent(selfID, "status_update", map[string]any{
		"status": map[string]any{"good": good, "bots": []any{}},
	})
}

func metaEvent(selfID int64, detail string, extra map[string]any) map[string]any {
	ts := time.Now().Unix()
	out := map[string]any{
		"id": fmt.Sprintf("%d-%d", ts, eventSeq.Add(1)), "time": float64(ts),
		"type": "meta", "detail_type": detail, "self": selfObj(selfID), "platform": "qq",
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}
