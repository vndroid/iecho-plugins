package sdk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTheProtocolAnswersHealthSettingsAndHooks(t *testing.T) {
	var word string
	handler := Handler(Plugin{
		Configure: func(raw json.RawMessage) error {
			var settings struct{ Word string }
			if err := json.Unmarshal(raw, &settings); err != nil {
				return err
			}
			if settings.Word == "no" {
				return errors.New("不接受")
			}
			word = settings.Word
			return nil
		},
		Hooks: map[string]Hook{
			"echo": func(ctx context.Context, payload json.RawMessage) (any, error) {
				return map[string]string{"word": word, "payload": string(payload)}, nil
			},
			"fail": func(ctx context.Context, payload json.RawMessage) (any, error) {
				return nil, errors.New("坏了")
			},
		},
	})
	do := func(method, path, body string) (int, string) {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(method, path, strings.NewReader(body)))
		return recorder.Code, strings.TrimSpace(recorder.Body.String())
	}
	if code, body := do("GET", "/health", ""); code != 200 || body != `{"api":1}` {
		t.Fatalf("health: %d %s", code, body)
	}
	if code, _ := do("PUT", "/config", `{"word":"hi"}`); code != http.StatusNoContent {
		t.Fatalf("config: %d", code)
	}
	if code, body := do("PUT", "/config", `{"word":"no"}`); code != 400 || !strings.Contains(body, "不接受") {
		t.Fatalf("refused config: %d %s", code, body)
	}
	if code, body := do("POST", "/hooks/echo", `{"a":1}`); code != 200 || body != `{"payload":"{\"a\":1}","word":"hi"}` {
		t.Fatalf("hook: %d %s", code, body)
	}
	if code, body := do("POST", "/hooks/echo", ""); code != 200 || !strings.Contains(body, `"payload":"{}"`) {
		t.Fatalf("empty payload: %d %s", code, body)
	}
	if code, body := do("POST", "/hooks/fail", ""); code != 500 || !strings.Contains(body, "坏了") {
		t.Fatalf("failing hook: %d %s", code, body)
	}
	if code, _ := do("POST", "/hooks/missing", ""); code != 404 {
		t.Fatalf("missing hook: %d", code)
	}
	if code, _ := do("POST", "/hooks/echo", "not json"); code != 400 {
		t.Fatalf("bad payload: %d", code)
	}
}

func TestServeNeedsTheHostsSocket(t *testing.T) {
	t.Setenv("IECHO_PLUGIN_SOCKET", "")
	if err := Serve(Plugin{}); err == nil || !strings.Contains(err.Error(), "plugin host") {
		t.Fatalf("got %v", err)
	}
}

func TestEventsReportTheirOutcome(t *testing.T) {
	handler := Handler(Plugin{Events: map[string]Event{
		"comment_submitted": func(ctx context.Context, payload json.RawMessage) error {
			switch string(payload) {
			case `"skip"`:
				return Skip("没有收件人")
			case `"fail"`:
				return fmt.Errorf("发送：%w", Fail("密钥无效"))
			case `"retry"`:
				return errors.New("暂时连不上")
			}
			return nil
		},
	}})
	for payload, want := range map[string]string{
		`"done"`:  `200 {"status":"done"}`,
		`"skip"`:  `200 {"message":"没有收件人","status":"skipped"}`,
		`"fail"`:  `422 {"error":"密钥无效"}`,
		`"retry"`: `503 {"error":"暂时连不上"}`,
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest("POST", "/events/comment_submitted", strings.NewReader(payload)))
		if got := fmt.Sprint(recorder.Code, " ", strings.TrimSpace(recorder.Body.String())); got != want {
			t.Fatalf("%s: %s, want %s", payload, got, want)
		}
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest("POST", "/events/other", strings.NewReader("{}")))
	if recorder.Code != 422 {
		t.Fatalf("unknown event: %d", recorder.Code)
	}
}
