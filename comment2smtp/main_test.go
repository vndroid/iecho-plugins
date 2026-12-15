package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"strings"
	"sync"
	"testing"
	"time"

	"iecho.local/plugins/sdk"
)

func values() map[string]any {
	return map[string]any{
		"authenticate": true, "host": "smtp.example.test", "port": 587, "security": 0, "username": "sender@example.com", "password": " secret ",
		"from_address": "sender@example.com", "sender_name": "评论提醒", "owner_mail": "owner@example.com",
		"notify_owner": true, "notify_guest": true, "notify_self": false, "owner_approved": true, "owner_waiting": true, "owner_spam": false,
		"title_owner": "[{site}]:《{title}》有新的评论", "title_guest": "[{site}]:您在《{title}》的评论被{action}",
		"guest_interval": 600, "site_hourly": 200, "source_hourly": 20,
	}
}
func configureHandler(t *testing.T, changes map[string]any) http.Handler {
	t.Helper()
	v := values()
	for k, x := range changes {
		v[k] = x
	}
	raw, _ := json.Marshal(v)
	log = &sentLog{now: time.Now}
	if err := log.open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	h := sdk.Handler(plugin())
	if code, body := do(h, "PUT", "/config", string(raw)); code != 204 {
		t.Fatalf("configure %d %s", code, body)
	}
	return h
}
func do(handler http.Handler, method, path, body string) (int, string) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if strings.HasPrefix(path, "/events/") {
		var e struct {
			Comment struct {
				ID json.Number `json:"id"`
			} `json:"comment"`
		}
		_ = json.Unmarshal([]byte(body), &e)
		request.Header.Set("X-IEcho-Event-Id", string(e.Comment.ID))
		request.Header.Set("X-IEcho-Site-Id", "test-site")
		request.Header.Set("X-IEcho-Event-Version", "1")
		request.Header.Set("X-IEcho-Event-Time", "1700000000")
	}
	handler.ServeHTTP(recorder, request)
	return recorder.Code, strings.TrimSpace(recorder.Body.String())
}

type parentComment = map[string]any

func submitted(id int, status, address, body string, parent parentComment, changes map[string]any) string {
	c := map[string]any{"id": id, "kind": "comment", "status": status, "author": "Guest <i>", "mail": address, "body": body, "ip": "203.0.113.5", "created_at": 1700000000, "permalink": "https://blog.example.com/archives/7/#comment-10", "by_target_author": false, "source": "ip:203.0.113.5"}
	for k, v := range changes {
		c[k] = v
	}
	e := map[string]any{"site": map[string]any{"title": "Test Site", "url": "https://blog.example.com/", "timezone": "Asia/Shanghai", "admin_comments_url": "https://blog.example.com/admin/manage/comments/"}, "target": map[string]any{"title": "Hello <World>", "author_mail": "author@example.com"}, "comment": c, "parent": parent}
	raw, _ := json.Marshal(e)
	return string(raw)
}
func parts(t *testing.T, raw string) (mail.Header, map[string]string) {
	t.Helper()
	message, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	_, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	reader := multipart.NewReader(message.Body, params["boundary"])
	out := map[string]string{}
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		kind, _, err := mime.ParseMediaType(part.Header.Get("Content-Type"))
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, part))
		if err != nil {
			t.Fatal(err)
		}
		out[kind] = string(b)
	}
	return message.Header, out
}

func TestOwnerAndGuestDeliveryMIMEAndReceipts(t *testing.T) {
	f := fakeServer(t, smtpOptions{})
	h := configureHandler(t, nil)
	code, body := do(h, "POST", "/events/comment_submitted", submitted(10, "approved", "reader@example.com", "First <b>comment</b>\nline", nil, nil))
	if code != 200 {
		t.Fatalf("send %d %s", code, body)
	}
	sent, auth, _ := f.snapshot()
	if len(sent) != 1 || sent[0].to != "owner@example.com" || len(auth) != 1 || auth[0] != "PLAIN:sender@example.com: secret " {
		t.Fatalf("delivery/auth: %+v %+v", sent, auth)
	}
	headers, content := parts(t, sent[0].raw)
	subject, _ := new(mime.WordDecoder).DecodeHeader(headers.Get("Subject"))
	from, err := mail.ParseAddress(headers.Get("From"))
	if err != nil || from.Name != "评论提醒" || from.Address != "sender@example.com" || subject != "[Test Site]:《Hello <World>》有新的评论" {
		t.Fatalf("headers: %v %s %v", from, subject, err)
	}
	for _, want := range []string{"First &lt;b&gt;comment&lt;/b&gt;<br>", "Hello &lt;World&gt;", "Guest &lt;i&gt;", "2023-11-15 06:13:20 (UTC+08:00)", "/admin/manage/comments/"} {
		if !strings.Contains(content["text/html"], want) {
			t.Errorf("missing %q", want)
		}
	}
	if !strings.Contains(content["text/plain"], "First <b>comment</b>") || headers.Get("Message-ID") == "" {
		t.Fatal("missing text alternative/id")
	}
	parent := parentComment{"id": 10, "status": "approved", "author": "Reader", "mail": "reader@example.com", "body": "First <b>comment"}
	event := submitted(11, "approved", "other@example.com", "A reply {mail}", parent, nil)
	if code, body := do(h, "POST", "/events/comment_submitted", event); code != 200 {
		t.Fatalf("reply %d %s", code, body)
	}
	sent, _, _ = f.snapshot()
	if len(sent) != 3 || sent[2].to != "reader@example.com" {
		t.Fatalf("reply recipients %+v", sent)
	}
	_, content = parts(t, sent[2].raw)
	if !strings.Contains(content["text/html"], "{mail}") || !strings.Contains(content["text/html"], "First &lt;b&gt;comment") {
		t.Fatal("template injection/escaping")
	}
	path := log.path
	log = &sentLog{now: time.Now}
	if err := log.open(strings.TrimSuffix(path, "/sent.json")); err != nil {
		t.Fatal(err)
	}
	if code, body := do(h, "POST", "/events/comment_submitted", event); code != 200 {
		t.Fatalf("retry %d %s", code, body)
	}
	sent, _, _ = f.snapshot()
	if len(sent) != 3 {
		t.Fatal("restart lost receipts")
	}
}

func TestRetrySendsOnlyMissingRecipient(t *testing.T) {
	f := fakeServer(t, smtpOptions{})
	f.refuse("reader@example.com", 451)
	h := configureHandler(t, nil)
	parent := parentComment{"id": 1, "status": "approved", "mail": "reader@example.com", "author": "Reader", "body": "x"}
	event := submitted(2, "approved", "a@example.com", "reply", parent, nil)
	if code, _ := do(h, "POST", "/events/comment_submitted", event); code != 503 {
		t.Fatalf("temporary refusal %d", code)
	}
	sent, _, _ := f.snapshot()
	if len(sent) != 1 || sent[0].to != "owner@example.com" {
		t.Fatalf("partial %+v", sent)
	}
	f.refuse("reader@example.com", 0)
	if code, body := do(h, "POST", "/events/comment_submitted", event); code != 200 {
		t.Fatalf("retry %d %s", code, body)
	}
	sent, _, _ = f.snapshot()
	if len(sent) != 2 || sent[1].to != "reader@example.com" {
		t.Fatal("owner sent twice")
	}
}

func TestValidationAndConfigurationAreOffline(t *testing.T) {
	f := fakeServer(t, smtpOptions{})
	h := configureHandler(t, map[string]any{"host": "", "username": "", "password": ""})
	if _, body := do(h, "POST", "/hooks/admin_banner", "{}"); !strings.Contains(body, "尚未配置") {
		t.Fatal(body)
	}
	for name, changes := range map[string]map[string]any{
		"URL": {"host": "smtp://example.com"}, "port": {"port": 0}, "TLS": {"security": 2}, "sender": {"from_address": "bad"}, "recipient": {"owner_mail": "bad"}, "password missing": {"password": ""}, "username missing": {"username": ""}, "injection": {"sender_name": "a\r\nBcc: x@example.com"}, "host header": {"host": "smtp.example.test\r\n" + "AUTH"}, "password control": {"password": "x\x00y"}, "limits": {"site_hourly": -1},
	} {
		t.Run(name, func(t *testing.T) {
			v := values()
			for k, x := range changes {
				v[k] = x
			}
			raw, _ := json.Marshal(map[string]any{"settings": v})
			if _, body := do(h, "POST", "/hooks/validate_settings", string(raw)); !strings.Contains(body, "error") {
				t.Fatal(body)
			}
		})
	}
	if _, body := do(h, "POST", "/events/comment_submitted", submitted(1, "approved", "a@example.com", "x", nil, nil)); !strings.Contains(body, "skipped") {
		t.Fatal(body)
	}
	_, _, commands := f.snapshot()
	if len(commands) != 0 {
		t.Fatal("validation made network requests")
	}
	// A rejected configuration preserves the last usable settings, and passwords stay exact.
	h = configureHandler(t, nil)
	prior := current.Load()
	if code, _ := do(h, "PUT", "/config", `{"host":"bad/host"}`); code != 400 || current.Load() != prior {
		t.Fatal("bad config applied")
	}
	if current.Load().Password != " secret " {
		t.Fatal("password trimmed")
	}
}

func TestDeliveryIdentityIsIndependentOfCommentAndSite(t *testing.T) {
	f := fakeServer(t, smtpOptions{})
	h := configureHandler(t, map[string]any{"notify_guest": false})
	send := func(id, site string) {
		request := httptest.NewRequest("POST", "/events/comment_submitted", strings.NewReader(submitted(123, "approved", "a@example.com", "same", nil, nil)))
		request.Header.Set("X-IEcho-Event-Id", id)
		request.Header.Set("X-IEcho-Site-Id", site)
		request.Header.Set("X-IEcho-Event-Version", "1")
		request.Header.Set("X-IEcho-Event-Time", "1700000000")
		response := httptest.NewRecorder()
		h.ServeHTTP(response, request)
		if response.Code != 200 {
			t.Errorf("%d %s", response.Code, response.Body.String())
		}
	}
	var workers sync.WaitGroup
	for range 4 {
		workers.Add(1)
		go func() { defer workers.Done(); send("91", "one") }()
	}
	workers.Wait()
	sent, _, _ := f.snapshot()
	if len(sent) != 1 {
		t.Fatal("duplicate concurrent event")
	}
	send("92", "one")
	send("91", "two")
	sent, _, _ = f.snapshot()
	if len(sent) != 3 {
		t.Fatal("distinct identity suppressed")
	}
}

func TestReceiptRetentionAndSourceLimit(t *testing.T) {
	f := fakeServer(t, smtpOptions{})
	h := configureHandler(t, map[string]any{"notify_owner": false, "guest_interval": 0, "source_hourly": 1})
	parent := parentComment{"id": 1, "status": "approved", "mail": "reader@example.com", "author": "Reader", "body": "x"}
	do(h, "POST", "/events/comment_submitted", submitted(2, "approved", "a@example.com", "x", parent, nil))
	parent["mail"] = "other@example.com"
	_, body := do(h, "POST", "/events/comment_submitted", submitted(3, "approved", "a@example.com", "x", parent, nil))
	if !strings.Contains(body, "该来源每小时") {
		t.Fatal(body)
	}
	now := time.Now()
	log.now = func() time.Time { return now.Add(2 * 24 * time.Hour) }
	do(h, "POST", "/events/comment_submitted", submitted(4, "approved", "a@example.com", "x", parent, nil))
	if !log.has("test-site:2:guest:reader@example.com") {
		t.Fatal("receipt pruned before retry window")
	}
	do(h, "POST", "/events/comment_submitted", submitted(2, "approved", "a@example.com", "x", parentComment{"id": 1, "status": "approved", "mail": "reader@example.com"}, nil))
	sent, _, _ := f.snapshot()
	if len(sent) != 2 {
		t.Fatal("old retry resent")
	}
}

func TestHeaderValuesCannotInjectRecipients(t *testing.T) {
	_ = fakeServer(t, smtpOptions{})
	_ = configureHandler(t, nil)
	s := current.Load()
	var e event
	_ = json.Unmarshal([]byte(submitted(1, "approved", "x@example.com", "body", nil, nil)), &e)
	e.Site.Title = "site\r\nBcc: victim@example.com"
	e.Target.Title = "title\nX-Fake: yes"
	s.TitleOwner = "{site} {title}"
	raw, err := wireMessage(context.Background(), s, &e, delivery{Kind: "owner", To: "owner@example.com"}, "site:1")
	if err != nil {
		t.Fatal(err)
	}
	headers, _ := parts(t, string(raw))
	if headers.Get("Bcc") != "" || headers.Get("X-Fake") != "" {
		t.Fatal("header injection")
	}
	e.Site.Title = strings.Repeat("中文", 150)
	e.Target.Title = strings.Repeat("标题", 150)
	raw, err = wireMessage(context.Background(), s, &e, delivery{Kind: "owner", To: "owner@example.com"}, "site:1")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(raw), "\r\n") {
		if len(line) > 998 {
			t.Fatalf("overlong MIME line: %d", len(line))
		}
	}
	headers, _ = parts(t, string(raw))
	decoded, err := new(mime.WordDecoder).DecodeHeader(headers.Get("Subject"))
	if err != nil || decoded != e.Site.Title+" "+e.Target.Title {
		t.Fatalf("folded subject: %v", err)
	}
}

func TestWhoIsNotifiedFollowsStatusAndSelfReplies(t *testing.T) {
	s := &settings{NotifyOwner: true, NotifyGuest: true, OwnerApproved: true, OwnerWaiting: true, OwnerMail: "owner@example.com"}
	var e event
	parent := `{"id":1,"status":"approved","mail":"reader@example.com"}`
	decode := func(text string) *event {
		e = event{}
		_ = json.Unmarshal([]byte(text), &e)
		return &e
	}
	kinds := func(ds []delivery) string {
		var out []string
		for _, d := range ds {
			out = append(out, d.Kind+":"+d.To)
		}
		return strings.Join(out, ",")
	}
	for text, want := range map[string]string{
		// A waiting reply tells the owner only; spam tells nobody by default.
		`{"comment":{"status":"waiting","mail":"x@example.com"},"parent":` + parent + `}`: "owner:owner@example.com",
		`{"comment":{"status":"spam","mail":"x@example.com"},"parent":` + parent + `}`:    "",
		// Replying to oneself, and the author replying, stay quiet unless notify_self.
		`{"comment":{"status":"approved","mail":"READER@example.com"},"parent":` + parent + `}`:                         "owner:owner@example.com",
		`{"comment":{"status":"approved","mail":"x@example.com","by_target_author":true},"parent":` + parent + `}`:      "guest:reader@example.com",
		`{"comment":{"status":"approved","mail":"x@example.com"},"parent":{"status":"waiting","mail":"r@example.com"}}`: "owner:owner@example.com",
	} {
		if got := kinds(recipients(s, decode(text))); got != want {
			t.Fatalf("%s: %s, want %s", text, got, want)
		}
	}
	s.NotifySelf = true
	if got := kinds(recipients(s, decode(`{"comment":{"status":"approved","mail":"reader@example.com","by_target_author":true},"parent":`+parent+`}`))); got != "owner:owner@example.com,guest:reader@example.com" {
		t.Fatalf("notify_self: %s", got)
	}
}

func TestOwnerFallbackTrackbackAndEmailLimits(t *testing.T) {
	f := fakeServer(t, smtpOptions{})
	h := configureHandler(t, map[string]any{"owner_mail": ""})
	do(h, "POST", "/events/comment_submitted", submitted(1, "approved", "owner@example.com", "x", nil, nil))
	sent, _, _ := f.snapshot()
	if len(sent) != 1 || sent[0].to != "author@example.com" {
		t.Fatal("author fallback")
	}
	if code, body := do(h, "POST", "/events/comment_submitted", submitted(2, "approved", "a@example.com", "x", nil, map[string]any{"kind": "trackback"})); code != 200 || !strings.Contains(body, "skipped") {
		t.Fatalf("trackback %d %s", code, body)
	}
	h = configureHandler(t, map[string]any{"notify_owner": false, "site_hourly": 2})
	parent := parentComment{"id": 1, "status": "approved", "author": "Reader", "mail": "r@example.com", "body": "x"}
	do(h, "POST", "/events/comment_submitted", submitted(3, "approved", "a@example.com", "x", parent, nil))
	_, body := do(h, "POST", "/events/comment_submitted", submitted(4, "approved", "b@example.com", "x", parent, nil))
	if !strings.Contains(body, "同一邮箱通知间隔") {
		t.Fatal(body)
	}
	parent["mail"] = "second@example.com"
	do(h, "POST", "/events/comment_submitted", submitted(5, "approved", "a@example.com", "x", parent, nil))
	parent["mail"] = "third@example.com"
	_, body = do(h, "POST", "/events/comment_submitted", submitted(6, "approved", "a@example.com", "x", parent, nil))
	if !strings.Contains(body, "全站每小时") {
		t.Fatal(body)
	}
	sent, _, _ = f.snapshot()
	if len(sent) != 3 {
		t.Fatalf("limits sent %d", len(sent))
	}
}

func TestAHeldReplyNotifiesTheVisitorOnceItIsApproved(t *testing.T) {
	f := fakeServer(t, smtpOptions{})
	h := configureHandler(t, nil)
	count := func() int {
		sent, _, _ := f.snapshot()
		return len(sent)
	}
	parent := parentComment{"id": 1, "status": "approved", "author": "Reader", "mail": "reader@example.com", "body": "x"}
	// moderated sends comment_status_changed for comment 2, as delivery id.
	moderated := func(id, before, status string) {
		t.Helper()
		body := strings.Replace(submitted(2, status, "a@example.com", "reply", parent, nil), "{", `{"before":"`+before+`",`, 1)
		request := httptest.NewRequest("POST", "/events/comment_status_changed", strings.NewReader(body))
		request.Header.Set("X-IEcho-Event-Id", id)
		request.Header.Set("X-IEcho-Site-Id", "test-site")
		request.Header.Set("X-IEcho-Event-Version", "1")
		request.Header.Set("X-IEcho-Event-Time", "1700000000")
		response := httptest.NewRecorder()
		h.ServeHTTP(response, request)
		if response.Code != 200 {
			t.Fatalf("%s to %s: %d %s", before, status, response.Code, response.Body.String())
		}
	}
	if code, body := do(h, "POST", "/events/comment_submitted", submitted(2, "waiting", "a@example.com", "reply", parent, nil)); code != 200 {
		t.Fatalf("submitted %d %s", code, body)
	}
	if count() != 1 {
		t.Fatalf("a held reply tells the owner only: %d", count())
	}
	moderated("20", "waiting", "spam")
	if count() != 1 {
		t.Fatalf("spam notified somebody: %d", count())
	}
	moderated("21", "spam", "approved")
	if count() != 2 {
		t.Fatalf("approval should email the visitor, not the owner again: %d", count())
	}
	sent, _, _ := f.snapshot()
	if sent[len(sent)-1].to != "reader@example.com" {
		t.Fatalf("recipient %+v", sent)
	}
	moderated("22", "approved", "waiting")
	moderated("23", "waiting", "approved")
	if count() != 2 {
		t.Fatalf("approving again sent the reply twice: %d", count())
	}
}

// edited is a comment_edited event for comment 5, delivered with event id.
func edited(t *testing.T, h http.Handler, id, status string, byAuthor bool) {
	t.Helper()
	var body map[string]any
	_ = json.Unmarshal([]byte(submitted(5, status, "ann@example.com", "new <b>text</b>", nil, nil)), &body)
	body["previous"] = map[string]any{"body": "old words"}
	body["editor"] = map[string]any{"id": 1, "name": "admin-login", "by_comment_author": byAuthor}
	raw, _ := json.Marshal(body)
	request := httptest.NewRequest("POST", "/events/comment_edited", strings.NewReader(string(raw)))
	request.Header.Set("X-IEcho-Event-Id", id)
	request.Header.Set("X-IEcho-Site-Id", "test-site")
	request.Header.Set("X-IEcho-Event-Version", "1")
	request.Header.Set("X-IEcho-Event-Time", "1700000000")
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	if response.Code != 200 {
		t.Fatalf("edited %s: %d %s", id, response.Code, response.Body.String())
	}
}

func TestAnEditedCommentTellsItsAuthorWhatChanged(t *testing.T) {
	f := fakeServer(t, smtpOptions{})
	count := func() int {
		sent, _, _ := f.snapshot()
		return len(sent)
	}
	// Off unless asked for: Typecho never sent such a notice.
	h := configureHandler(t, nil)
	edited(t, h, "30", "approved", false)
	if count() != 0 {
		t.Fatalf("sent while off: %d", count())
	}
	h = configureHandler(t, map[string]any{"notify_edited": true})
	edited(t, h, "31", "approved", false)
	sent, _, _ := f.snapshot()
	if len(sent) != 1 || sent[0].to != "ann@example.com" {
		t.Fatalf("delivery %+v", sent)
	}
	headers, content := parts(t, sent[0].raw)
	if subject, _ := new(mime.WordDecoder).DecodeHeader(headers.Get("Subject")); subject != "[Test Site]:您在《Hello <World>》的评论被修改" {
		t.Fatalf("subject %q", subject)
	}
	for _, want := range []string{"修改前：", "old words", "修改后：", "new &lt;b&gt;text&lt;/b&gt;", "的评论已被修改"} {
		if !strings.Contains(content["text/html"], want) {
			t.Fatalf("html lacks %q", want)
		}
	}
	if !strings.Contains(content["text/plain"], "修改前：old words\n修改后：new <b>text</b>") {
		t.Fatalf("plain text %q", content["text/plain"])
	}
	// The editor's account name may be the one it signs in with.
	if strings.Contains(content["text/html"], "admin-login") || strings.Contains(content["text/html"], "{") {
		t.Fatal("html shows the editor or an unfilled field")
	}
	// A waiting comment's address nobody has looked at; an author editing their own words knows.
	edited(t, h, "32", "waiting", false)
	edited(t, h, "33", "approved", true)
	// A second edit within the interval is held back, but a reply notice to the same address is not.
	edited(t, h, "34", "approved", false)
	if count() != 1 {
		t.Fatalf("sent %d after waiting, own and repeated edits", count())
	}
	parent := parentComment{"id": 5, "status": "approved", "author": "Ann", "mail": "ann@example.com", "body": "x"}
	if code, body := do(h, "POST", "/events/comment_submitted", submitted(6, "approved", "bob@example.com", "reply", parent, nil)); code != 200 {
		t.Fatalf("reply %d %s", code, body)
	}
	sent, _, _ = f.snapshot()
	if len(sent) != 3 || sent[2].to != "ann@example.com" {
		t.Fatalf("after the reply: %+v", sent)
	}
}

func TestActionNamesWhatHappenedInEverySubject(t *testing.T) {
	f := fakeServer(t, smtpOptions{})
	h := configureHandler(t, map[string]any{"title_owner": "[{site}]:《{title}》有{action}", "title_guest": "您在《{title}》的评论有了{action}"})
	parent := parentComment{"id": 40, "status": "approved", "author": "Reader", "mail": "reader@example.com", "body": "First"}
	if code, body := do(h, "POST", "/events/comment_submitted", submitted(41, "approved", "other@example.com", "A reply", parent, nil)); code != 200 {
		t.Fatalf("send %d %s", code, body)
	}
	sent, _, _ := f.snapshot()
	if len(sent) != 2 {
		t.Fatalf("sent %d", len(sent))
	}
	for i, want := range []string{"[Test Site]:《Hello <World>》有新评论", "您在《Hello <World>》的评论有了回复"} {
		headers, _ := parts(t, sent[i].raw)
		if subject, _ := new(mime.WordDecoder).DecodeHeader(headers.Get("Subject")); subject != want {
			t.Fatalf("subject %d %q", i, subject)
		}
	}
}
