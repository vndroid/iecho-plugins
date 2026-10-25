package main

import (
	"net/http/httptest"
	"strings"
	"testing"

	"iecho.local/plugins/sdk"
)

func TestTheWordIsTheTopBarLabel(t *testing.T) {
	handler := sdk.Handler(plugin())
	do := func(method, path, body string) string {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(method, path, strings.NewReader(body)))
		return strings.TrimSpace(recorder.Body.String())
	}
	if got := do("POST", "/hooks/admin_nav", `{"user":{"name":"admin"}}`); got != "null" {
		t.Fatalf("before settings: %s", got)
	}
	do("PUT", "/config", `{"word":" 你好，世界 "}`)
	if got := do("POST", "/hooks/admin_nav", ""); got != `{"text":"你好，世界","type":"success"}` {
		t.Fatalf("label: %s", got)
	}
	do("PUT", "/config", `{"word":"  "}`)
	if got := do("POST", "/hooks/admin_nav", ""); got != "null" {
		t.Fatalf("emptied: %s", got)
	}
}
