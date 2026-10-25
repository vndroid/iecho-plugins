package sdk

import (
	"context"
	"encoding/json"
	"errors"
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
