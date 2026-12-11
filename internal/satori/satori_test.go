package satori

import (
	"encoding/json"
	"testing"

	"github.com/Mrs4s/MiraiGo/client"
	"github.com/tidwall/gjson"

	"github.com/KudouShinnyan/go-cqhttp/coolq"
)

func testAdapter() *Adapter {
	return NewAdapter(&coolq.CQBot{Client: client.NewClientEmpty()})
}

func TestContentRoundtrip(t *testing.T) {
	cq := `[CQ:at,qq=123456] hello [CQ:image,file=abc.png]`
	s := FromCQ(cq)
	if s != `<at id="123456"/> hello <img src="abc.png"/>` {
		t.Fatalf("FromCQ: %q", s)
	}
	elems := toElements(s)
	if len(elems) != 3 || elems[0].Get("qq") != "123456" || elems[1].Get("text") != " hello " || elems[2].Get("file") != "abc.png" {
		t.Fatalf("toElements: %+v", elems)
	}
	b, _ := json.Marshal(elems)
	if !gjson.ValidBytes(b) {
		t.Fatal("elements not serializable")
	}
	if got := toContent(elems); got != s {
		t.Fatalf("toContent: %q", got)
	}
}

func TestParseChannel(t *testing.T) {
	for _, tc := range []struct {
		in, kind string
		id       int64
	}{
		{"private:123", "private", 123},
		{"group:456", "group", 456},
		{"789", "group", 789},
	} {
		k, id := ParseChannel(tc.in)
		if k != tc.kind || id != tc.id {
			t.Fatalf("ParseChannel(%s) = %s,%d", tc.in, k, id)
		}
	}
	if ChannelID("private", 123) != "private:123" {
		t.Fatal("ChannelID")
	}
}

func TestSignalOpcodes(t *testing.T) {
	if OpEvent != 0 || OpPing != 1 || OpPong != 2 || OpIdentify != 3 || OpReady != 4 {
		t.Fatal("opcode mismatch with Satori v1")
	}
}

func TestLoginGet(t *testing.T) {
	a := testAdapter()
	status, body := a.Call("login.get", gjson.Result{})
	if status != 200 {
		t.Fatalf("login.get status %d", status)
	}
	login, ok := body.(Login)
	if !ok || login.Platform != "qq" || len(login.Features) == 0 {
		t.Fatalf("login.get body %T", body)
	}
	if status, _ = a.Call("does.not.exist", gjson.Result{}); status != 404 {
		t.Fatalf("unknown API should be 404, got %d", status)
	}
}

func TestSatoriContent(t *testing.T) {
	if got := satoriContent(gjson.Parse(`"hi &#91;CQ:face&#93; bye"`)); got != "hi [CQ:face] bye" {
		t.Fatalf("string message: %q", got)
	}
	arr := gjson.Parse(`[{"type":"text","data":{"text":"a"}},{"type":"at","data":{"qq":"1"}},{"type":"text","data":{"text":"b"}}]`)
	if got := satoriContent(arr); got != `a<at id="1"/>b` {
		t.Fatalf("array message: %q", got)
	}
}

func TestConvertEventTimestamp(t *testing.T) {
	v11 := []byte(`{"time":1700000000,"post_type":"message","message_type":"group","message_id":-123,"group_id":888,"user_id":999,"message":"[CQ:at,qq=1] hello","sender":{"nickname":"tester"}}`)
	ev, err := testAdapter().ConvertEvent(v11, 7)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Timestamp != 1700000000000 {
		t.Fatalf("timestamp must be milliseconds, got %d", ev.Timestamp)
	}
	if ev.SN != 7 || ev.Type != "message-created" || ev.Login.Platform != "qq" {
		t.Fatalf("event: %+v", ev)
	}
	if ev.Channel == nil || ev.Channel.ID != "group:888" || ev.Message == nil {
		t.Fatalf("channel/message: %+v", ev)
	}
	if ev.Message.Content != `<at id="1"/> hello` {
		t.Fatalf("content: %q", ev.Message.Content)
	}
}

func TestNoticeEventNotAMessage(t *testing.T) {
	v11 := []byte(`{"time":1700000000,"post_type":"notice","notice_type":"notify","sub_type":"poke","group_id":888,"user_id":999,"target_id":1}`)
	ev, err := testAdapter().ConvertEvent(v11, 1)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Type == "message-created" {
		t.Fatal("poke notice must not be reported as a created message")
	}
	if ev.Type != "internal" || ev.NativeType != "notice.notify" {
		t.Fatalf("internal event: %+v", ev)
	}
}
