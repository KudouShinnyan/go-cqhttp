package ob12

import (
	"encoding/json"
	"testing"

	"github.com/tidwall/gjson"
	"github.com/vmihailenco/msgpack/v5"

	"github.com/KudouShinnyan/go-cqhttp/pkg/onebot"
)

func TestDecodeActionJSON(t *testing.T) {
	a, err := DecodeAction([]byte(`{"action":"send_message","params":{"detail_type":"group","group_id":"123","message":[{"type":"text","data":{"text":"hi"}}]},"echo":"e1"}`), "application/json")
	if err != nil {
		t.Fatal(err)
	}
	if a.Action != "send_message" || a.Echo != "e1" || a.Params.Get("detail_type").Str != "group" {
		t.Fatalf("bad action: %+v", a)
	}
}

func TestDecodeActionMsgPack(t *testing.T) {
	src := map[string]any{"action": "get_status", "params": map[string]any{}, "echo": "m1"}
	b, err := msgpack.Marshal(src)
	if err != nil {
		t.Fatal(err)
	}
	a, err := DecodeAction(b, "application/msgpack")
	if err != nil {
		t.Fatal(err)
	}
	if a.Action != "get_status" || a.Echo != "m1" {
		t.Fatalf("bad msgpack action: %+v", a)
	}
	out, ct, err := EncodeResponse(map[string]any{"status": "ok", "retcode": int64(0)}, "application/msgpack")
	if err != nil || ct != "application/msgpack" {
		t.Fatalf("encode: %v %s", err, ct)
	}
	var back map[string]any
	if err = msgpack.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	if back["status"] != "ok" {
		t.Fatalf("roundtrip: %v", back)
	}
}

func TestDecodeActionRejectsJunk(t *testing.T) {
	for _, b := range [][]byte{nil, []byte(`[]`), []byte(`not json`)} {
		if _, err := DecodeAction(b, "application/json"); err == nil {
			t.Fatalf("expected error for %q", b)
		}
	}
}

func TestIDParams(t *testing.T) {
	p := idParams{gjson.Parse(`{"user_id":"123456","group_id":"789","message":"hello","count":"abc"}`)}
	if p.Get("user_id").Int() != 123456 || p.Get("group_id").Int() != 789 {
		t.Fatalf("id not numeric: %s / %s", p.Get("user_id").Raw, p.Get("group_id").Raw)
	}
	if p.Get("message").Str != "hello" || p.Get("count").Str != "abc" {
		t.Fatal("non-ID fields changed")
	}
}

func TestSupportedActionsHonest(t *testing.T) {
	a := &Adapter{}
	list := a.SupportedActions()
	seen := make(map[string]bool)
	for _, s := range list {
		if seen[s] {
			t.Fatalf("duplicate action: %s", s)
		}
		seen[s] = true
	}
	for _, want := range []string{"get_supported_actions", "get_status", "get_version", "get_latest_events", "send_message", "get_self_info"} {
		if !seen[want] {
			t.Fatalf("missing action: %s", want)
		}
	}
	v12 := make(map[string]bool)
	for _, s := range onebot.V12.SupportedActions {
		v12[s] = true
	}
	for _, s := range onebot.V11.SupportedActions {
		if !v12[s] && seen[s] {
			t.Fatalf("V11-only action advertised as V12: %s", s)
		}
	}
}

func TestResponseNormalizeAndEcho(t *testing.T) {
	a := &Adapter{}
	resp := a.Execute(Action{Action: "get_supported_actions"})
	if resp["status"] != "ok" || resp["retcode"] != int64(0) {
		t.Fatalf("meta response: %v", resp)
	}
	resp = a.Execute(Action{Action: "get_version", Echo: "v1"})
	if resp["echo"] != "v1" {
		t.Fatalf("echo lost: %v", resp)
	}
	if got := normalizeResponse(map[string]any{"status": "failed", "retcode": 1404}, nil)["retcode"]; got != int64(10002) {
		t.Fatalf("retcode mapping: %v", got)
	}
	if got := normalizeResponse(map[string]any{"status": "failed", "retcode": 100}, nil)["retcode"]; got != int64(20001) {
		t.Fatalf("handler retcode: %v", got)
	}
}

func TestConvertEventIsClean(t *testing.T) {
	v11 := []byte(`{"time":1700000000,"self_id":10001,"post_type":"message","message_type":"group","sub_type":"normal","message_id":-123,"group_id":888,"user_id":999,"raw_message":"[CQ:at,qq=999] hi","font":0,"message":"[CQ:at,qq=999] hi","sender":{"nickname":"tester"}}`)
	ev, err := ConvertEvent(v11, 10001)
	if err != nil {
		t.Fatal(err)
	}
	if ev["type"] != "message" || ev["detail_type"] != "group" || ev["sub_type"] != "normal" {
		t.Fatalf("event type: %v", ev)
	}
	for _, junk := range []string{"post_type", "message_type", "self_id", "raw_message", "font", "sender"} {
		if _, ok := ev[junk]; ok {
			t.Fatalf("V11 field leaked into V12 event: %s", junk)
		}
	}
	segs, ok := ev["message"].([]any)
	if !ok || len(segs) == 0 {
		t.Fatalf("message not converted to segments: %v", ev["message"])
	}
	b, _ := json.Marshal(ev)
	if !gjson.ValidBytes(b) {
		t.Fatal("event not serializable")
	}
	first, _ := ConvertEvent(v11, 10001)
	second, _ := ConvertEvent(v11, 10001)
	if first["id"] == second["id"] {
		t.Fatal("event ids must be unique")
	}
}

func TestMetaEvents(t *testing.T) {
	for _, ev := range []map[string]any{
		ConnectEvent(10001), HeartbeatEvent(10001, 5000), StatusUpdateEvent(10001, true),
	} {
		if ev["type"] != "meta" || ev["platform"] != "qq" || ev["id"] == "" {
			t.Fatalf("bad meta event: %v", ev)
		}
	}
}
