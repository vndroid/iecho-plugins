package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"iecho.local/plugins/sdk"
)

const testToken = "123456789:AAHabcdefghijklmnopqrstuvwxyz0123"

// fakeTelegram answers like the Bot API: answers maps a method to the JSON it returns.
type fakeTelegram struct {
	mu      sync.Mutex
	calls   []string
	sent    []map[string]any
	answers map[string]string
	server  *httptest.Server
}

func setup(t *testing.T, changes map[string]any) (*fakeTelegram, http.Handler) {
	t.Helper()
	fake := &fakeTelegram{answers: map[string]string{
		"getMe":       `{"ok":true,"result":{"id":1,"username":"iecho_bot"}}`,
		"sendMessage": `{"ok":true,"result":{"message_id":7}}`,
	}}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := r.URL.Path[strings.LastIndexByte(r.URL.Path, '/')+1:]
		var body map[string]any
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		fake.mu.Lock()
		defer fake.mu.Unlock()
		fake.calls = append(fake.calls, r.URL.Path)
		if method == "sendMessage" {
			fake.sent = append(fake.sent, body)
		}
		_, _ = io.WriteString(w, fake.answers[method])
	}))
	t.Cleanup(fake.server.Close)
	log = &sentLog{now: time.Now}
	if err := log.open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	values := map[string]any{
		"bot_token": testToken, "chat_id": "-1001234567890", "thread_id": 0,
		"notify_approved": true, "notify_waiting": true, "notify_spam": false, "notify_self": false,
		"silent": false, "api_base": fake.server.URL + "/", "proxy": "",
	}
	for key, value := range changes {
		values[key] = value
	}
	raw, _ := json.Marshal(values)
	handler := sdk.Handler(plugin())
	if code, body := do(handler, "PUT", "/config", string(raw)); code != http.StatusNoContent {
		t.Fatalf("config: %d %s", code, body)
	}
	return fake, handler
}

func do(handler http.Handler, method, path, body string) (int, string) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if strings.HasPrefix(path, "/events/") {
		var event struct {
			Comment struct {
				ID json.Number `json:"id"`
			} `json:"comment"`
		}
		_ = json.Unmarshal([]byte(body), &event)
		request.Header.Set("X-IEcho-Event-Id", string(event.Comment.ID))
		request.Header.Set("X-IEcho-Site-Id", "test-site")
		request.Header.Set("X-IEcho-Event-Version", "1")
		request.Header.Set("X-IEcho-Event-Time", "1700000000")
	}
	handler.ServeHTTP(recorder, request)
	return recorder.Code, strings.TrimSpace(recorder.Body.String())
}

func submitted(id int, status string, reply bool, changes map[string]any) string {
	c := map[string]any{
		"id": id, "kind": "comment", "status": status, "author": "Ann_(1)", "mail": "ann.b@example.com",
		"body": "好文！*粗体* [链接](x) 1.5 - 2 = ?", "permalink": "https://blog.example.com/archives/7/#comment-1",
		"by_target_author": false,
	}
	for key, value := range changes {
		c[key] = value
	}
	event := map[string]any{"target": map[string]any{"title": "Hello (World)"}, "comment": c}
	if reply {
		event["parent"] = map[string]any{"author": "Bob"}
	}
	raw, _ := json.Marshal(event)
	return string(raw)
}

func TestACommentIsSentAsMarkdownV2(t *testing.T) {
	fake, handler := setup(t, nil)
	code, body := do(handler, "POST", "/events/comment_submitted", submitted(1, "approved", false, nil))
	if code != 200 || body != `{"status":"done"}` {
		t.Fatalf("event: %d %s", code, body)
	}
	if len(fake.sent) != 1 {
		t.Fatalf("sent: %v", fake.sent)
	}
	sent := fake.sent[0]
	want := strings.Join([]string{
		`*新评论* · [Hello \(World\)](https://blog.example.com/archives/7/#comment-1)`,
		`*Username:* Ann\_\(1\)`,
		`*E\-mail:* ann\.b@example\.com`,
		`*Comment:* 好文！\*粗体\* \[链接\]\(x\) 1\.5 \- 2 \= ?`,
	}, "\n")
	if sent["text"] != want {
		t.Fatalf("text:\n%s\nwant:\n%s", sent["text"], want)
	}
	if sent["parse_mode"] != "MarkdownV2" || sent["chat_id"] != "-1001234567890" || sent["disable_notification"] != false {
		t.Fatalf("fields: %v", sent)
	}
	if _, threaded := sent["message_thread_id"]; threaded {
		t.Fatal("no thread unless set")
	}
	if !strings.HasSuffix(fake.calls[0], "/bot"+testToken+"/sendMessage") {
		t.Fatalf("path: %s", fake.calls[0])
	}
	// A retry of the same event sends nothing more.
	do(handler, "POST", "/events/comment_submitted", submitted(1, "approved", false, nil))
	if len(fake.sent) != 1 {
		t.Fatal("a comment is sent once")
	}
}

func TestRepliesStatusesAndSettingsShapeTheMessage(t *testing.T) {
	fake, handler := setup(t, map[string]any{"thread_id": 42, "silent": true})
	do(handler, "POST", "/events/comment_submitted", submitted(2, "waiting", true, map[string]any{"body": strings.Repeat("长", 3100)}))
	text := fake.sent[0]["text"].(string)
	if !strings.HasPrefix(text, "*新回复（待审核）*") || !strings.Contains(text, "\n*Reply to:* Bob\n") {
		t.Fatalf("reply: %s", text)
	}
	if !strings.HasSuffix(text, strings.Repeat("长", 3000)+"…") {
		t.Fatal("long comments are cut")
	}
	if fake.sent[0]["message_thread_id"] != float64(42) || fake.sent[0]["disable_notification"] != true {
		t.Fatalf("thread and silence: %v", fake.sent[0])
	}
	for _, item := range []struct {
		status  string
		changes map[string]any
		reason  string
	}{
		{"spam", nil, "该状态的评论不推送"},
		{"approved", map[string]any{"kind": "pingback"}, "引用不推送"},
		{"approved", map[string]any{"by_target_author": true}, "博主自己的评论不推送"},
	} {
		_, body := do(handler, "POST", "/events/comment_submitted", submitted(3, item.status, false, item.changes))
		if !strings.Contains(body, item.reason) {
			t.Fatalf("%s: %s", item.reason, body)
		}
	}
	if len(fake.sent) != 1 {
		t.Fatalf("skipped ones are not sent: %d", len(fake.sent))
	}
}

func TestRefusalsFailForGoodAndOtherErrorsAreRetried(t *testing.T) {
	fake, handler := setup(t, nil)
	fake.answers["sendMessage"] = `{"ok":false,"error_code":403,"description":"Forbidden: bot was kicked from the supergroup chat"}`
	code, body := do(handler, "POST", "/events/comment_submitted", submitted(4, "approved", false, nil))
	if code != 422 || !strings.Contains(body, "bot was kicked") {
		t.Fatalf("refused: %d %s", code, body)
	}
	fake.answers["sendMessage"] = `{"ok":false,"error_code":400,"description":"Bad Request: group chat was upgraded to a supergroup chat","parameters":{"migrate_to_chat_id":-1009876}}`
	if _, body = do(handler, "POST", "/events/comment_submitted", submitted(4, "approved", false, nil)); !strings.Contains(body, "请把 Chat ID 改为 -1009876") {
		t.Fatalf("migrated: %s", body)
	}
	fake.answers["sendMessage"] = `{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":17}}`
	if code, body = do(handler, "POST", "/events/comment_submitted", submitted(4, "approved", false, nil)); code != 503 || !strings.Contains(body, "17 秒后") {
		t.Fatalf("flood: %d %s", code, body)
	}
	fake.answers["sendMessage"] = "<html>Bad Gateway</html>"
	if code, _ = do(handler, "POST", "/events/comment_submitted", submitted(4, "approved", false, nil)); code != 503 {
		t.Fatalf("outage: %d", code)
	}
	// Unreachable: the token stays out of the error.
	fake.server.Close()
	_, body = do(handler, "POST", "/events/comment_submitted", submitted(4, "approved", false, nil))
	if !strings.Contains(body, "无法连接 Telegram") || strings.Contains(body, testToken) {
		t.Fatalf("unreachable: %s", body)
	}
}

func TestSettingsAreCheckedAndTried(t *testing.T) {
	fake, handler := setup(t, map[string]any{"bot_token": ""})
	if _, body := do(handler, "POST", "/hooks/admin_banner", "{}"); !strings.Contains(body, "尚未配置") {
		t.Fatalf("banner: %s", body)
	}
	if _, body := do(handler, "POST", "/events/comment_submitted", submitted(5, "approved", false, nil)); !strings.Contains(body, "skipped") {
		t.Fatalf("unconfigured: %s", body)
	}
	form := func(changes string) string {
		return `{"settings":{"bot_token":"` + testToken + `","chat_id":"@iecho_channel","thread_id":0,"api_base":"` +
			fake.server.URL + `","proxy":""` + changes + `}}`
	}
	for changes, want := range map[string]string{
		`,"bot_token":"nope"`:        "机器人 Token 的格式不对",
		`,"chat_id":"chat"`:          "Chat ID 应为",
		`,"chat_id":""`:              "还需要填写 Chat ID",
		`,"api_base":"ftp://x"`:      "API 地址应为",
		`,"proxy":"ftp://p:1"`:       "代理应为",
		`,"proxy":"socks5://p:1080"`: "null",
	} {
		_, body := do(handler, "POST", "/hooks/validate_settings", form(changes))
		if !strings.Contains(body, want) {
			t.Fatalf("%s: %s, want %s", changes, body, want)
		}
	}
	_, body := do(handler, "POST", "/hooks/test_settings", form(""))
	if !strings.Contains(body, `"type":"success"`) || !strings.Contains(body, "@iecho_bot") || !strings.Contains(body, "@iecho_channel") {
		t.Fatalf("test: %s", body)
	}
	last := fake.sent[len(fake.sent)-1]
	if last["chat_id"] != "@iecho_channel" || last["disable_notification"] != true || !strings.HasPrefix(last["text"].(string), "*新评论* · [测试文章]") {
		t.Fatalf("test message: %v", last)
	}
	fake.answers["getMe"] = `{"ok":false,"error_code":401,"description":"Unauthorized"}`
	if _, body = do(handler, "POST", "/hooks/test_settings", form("")); !strings.Contains(body, `"type":"error"`) || !strings.Contains(body, "Unauthorized") {
		t.Fatalf("bad token: %s", body)
	}
	fake.answers["getMe"] = `{"ok":true,"result":{"username":"iecho_bot"}}`
	fake.answers["sendMessage"] = `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`
	if _, body = do(handler, "POST", "/hooks/test_settings", form("")); !strings.Contains(body, "chat not found") {
		t.Fatalf("bad chat: %s", body)
	}
}

func TestSettingsPreviewMatchesACommentAndUsesUnsavedDestination(t *testing.T) {
	fake, handler := setup(t, nil)
	form, _ := json.Marshal(map[string]any{"settings": map[string]any{
		"bot_token": testToken, "chat_id": "@preview_channel", "thread_id": 42,
		"api_base": fake.server.URL, "proxy": "",
	}})
	if _, body := do(handler, "POST", "/hooks/test_settings", string(form)); !strings.Contains(body, `"type":"success"`) {
		t.Fatal(body)
	}
	preview := fake.sent[0]
	if preview["chat_id"] != "@preview_channel" || preview["message_thread_id"] != float64(42) || preview["disable_notification"] != true || preview["parse_mode"] != "MarkdownV2" {
		t.Fatalf("preview did not use unsaved destination and silent Markdown: %v", preview)
	}
	for _, text := range []string{"*Username:* 测试用户", `*E\-mail:* test@example\.com`, "*Comment:* 这是一条测试评论，用于预览评论提醒模板。", "https://example.com/archives/test.html#comment-1"} {
		if !strings.Contains(preview["text"].(string), text) {
			t.Fatalf("missing sample field %s: %v", text, preview)
		}
	}
	// The same data delivered as a real comment must produce exactly the same body.
	sample := `{"target":{"title":"测试文章"},"comment":{"id":1,"kind":"comment","status":"approved","author":"测试用户","mail":"test@example.com","body":"这是一条测试评论，用于预览评论提醒模板。","permalink":"https://example.com/archives/test.html#comment-1"}}`
	if _, body := do(handler, "POST", "/events/comment_submitted", sample); !strings.Contains(body, `"status":"done"`) {
		t.Fatal(body)
	}
	actual := fake.sent[1]
	if actual["text"] != preview["text"] {
		t.Fatalf("preview differs from comment: %v vs %v", preview, actual)
	}
	if actual["chat_id"] != "-1001234567890" || actual["disable_notification"] != false {
		t.Fatalf("testing changed saved settings: %v", actual)
	}
}

func TestDeliveryIdentityIsIndependentOfCommentAndSite(t *testing.T) {
	fake, handler := setup(t, nil)
	send := func(id, site string) {
		request := httptest.NewRequest("POST", "/events/comment_submitted", strings.NewReader(submitted(123, "approved", false, nil)))
		request.Header.Set("X-IEcho-Event-Id", id)
		request.Header.Set("X-IEcho-Site-Id", site)
		request.Header.Set("X-IEcho-Event-Version", "1")
		request.Header.Set("X-IEcho-Event-Time", "1700000000")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != 200 {
			t.Errorf("%d: %s", response.Code, response.Body.String())
		}
	}
	var workers sync.WaitGroup
	for range 4 {
		workers.Add(1)
		go func() { defer workers.Done(); send("91", "site-one") }()
	}
	workers.Wait()
	if len(fake.sent) != 1 {
		t.Fatalf("duplicate concurrent delivery: %d", len(fake.sent))
	}
	send("92", "site-one")
	send("91", "site-two")
	if len(fake.sent) != 3 {
		t.Fatalf("distinct event/site suppressed: %d", len(fake.sent))
	}
}

// withFields adds top-level fields to an event, as comment_status_changed and comment_edited carry.
func withFields(raw string, fields map[string]any) string {
	var event map[string]any
	_ = json.Unmarshal([]byte(raw), &event)
	for key, value := range fields {
		event[key] = value
	}
	out, _ := json.Marshal(event)
	return string(out)
}

func TestStatusChangesAndEditsArePushedOnlyWhenAskedFor(t *testing.T) {
	moved := withFields(submitted(4, "approved", false, nil), map[string]any{"before": "waiting"})
	edited := withFields(submitted(5, "approved", false, map[string]any{"body": "改过的 *话*"}), map[string]any{
		"previous": map[string]any{"body": "原来的话"},
		"editor":   map[string]any{"id": 1, "name": "Admin_1", "by_comment_author": false},
	})
	// Off by default: Typecho's original only pushed new comments.
	fake, handler := setup(t, nil)
	for path, reason := range map[string]string{
		"/events/comment_status_changed": "评论状态变化不推送", "/events/comment_edited": "评论修改不推送",
	} {
		body := moved
		if strings.HasSuffix(path, "edited") {
			body = edited
		}
		if _, answer := do(handler, "POST", path, body); !strings.Contains(answer, reason) {
			t.Fatalf("%s: %s", path, answer)
		}
	}
	if len(fake.sent) != 0 {
		t.Fatalf("sent while off: %d", len(fake.sent))
	}
	// On, whatever the new comments' switches say: spam is not pushed when new, but a move to it is.
	fake, handler = setup(t, map[string]any{"notify_status": true, "notify_edited": true, "notify_spam": false})
	do(handler, "POST", "/events/comment_status_changed", moved)
	do(handler, "POST", "/events/comment_status_changed", withFields(submitted(6, "spam", false, nil), map[string]any{"before": "approved"}))
	do(handler, "POST", "/events/comment_edited", edited)
	if len(fake.sent) != 3 {
		t.Fatalf("sent %d", len(fake.sent))
	}
	if text := fake.sent[0]["text"].(string); !strings.HasPrefix(text, "*评论状态变化：待审核 → 已通过* · [Hello \\(World\\)]") || !strings.Contains(text, "\n*Comment:* ") {
		t.Fatalf("status change: %s", text)
	}
	if text := fake.sent[1]["text"].(string); !strings.HasPrefix(text, "*评论状态变化：已通过 → 垃圾*") {
		t.Fatalf("to spam: %s", text)
	}
	want := strings.Join([]string{
		`*评论被修改* · [Hello \(World\)](https://blog.example.com/archives/7/#comment-1)`,
		`*Username:* Ann\_\(1\)`,
		`*E\-mail:* ann\.b@example\.com`,
		`*Edited by:* Admin\_1`,
		`*Before:* 原来的话`,
		`*After:* 改过的 \*话\*`,
	}, "\n")
	if text := fake.sent[2]["text"].(string); text != want {
		t.Fatalf("edit:\n%s\nwant:\n%s", text, want)
	}
	// Trackbacks are left out here too.
	if _, answer := do(handler, "POST", "/events/comment_edited", withFields(submitted(7, "approved", false, map[string]any{"kind": "trackback"}), map[string]any{"previous": map[string]any{"body": "x"}})); !strings.Contains(answer, "引用不推送") {
		t.Fatalf("trackback: %s", answer)
	}
	// Two long texts share one message's room.
	long := withFields(submitted(8, "approved", false, map[string]any{"body": strings.Repeat("新", 3000)}), map[string]any{
		"previous": map[string]any{"body": strings.Repeat("旧", 3000)},
	})
	do(handler, "POST", "/events/comment_edited", long)
	text := fake.sent[len(fake.sent)-1]["text"].(string)
	if !strings.Contains(text, strings.Repeat("旧", 1500)+"…\n") || !strings.HasSuffix(text, strings.Repeat("新", 1500)+"…") || len([]rune(text)) > 4096 {
		t.Fatalf("long edit is %d characters", len([]rune(text)))
	}
}
