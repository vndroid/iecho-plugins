package main

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"iecho.local/plugins/sdk"
)

// fakeMailGun records the emails it is given and answers with status.
type fakeMailGun struct {
	mu     sync.Mutex
	sent   []url.Values
	auth   []string
	paths  []string
	status int
}

func setup(t *testing.T, changes map[string]any) (*fakeMailGun, http.Handler) {
	t.Helper()
	fake := &fakeMailGun{status: 200}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/hitokoto" {
			_, _ = io.WriteString(w, `{"hitokoto":"一句话","from":"某处"}`)
			return
		}
		_ = r.ParseForm()
		fake.mu.Lock()
		defer fake.mu.Unlock()
		fake.paths = append(fake.paths, r.Host+r.URL.Path)
		fake.auth = append(fake.auth, r.Header.Get("Authorization"))
		if fake.status != 200 {
			w.WriteHeader(fake.status)
			_, _ = io.WriteString(w, "Forbidden")
			return
		}
		fake.sent = append(fake.sent, r.PostForm)
		_, _ = io.WriteString(w, `{"message":"Queued. Thank you."}`)
	}))
	t.Cleanup(server.Close)
	oldAPI, oldLine := api, hitokoto
	api = []string{server.URL + "/us", server.URL + "/eu"}
	hitokoto = server.URL + "/hitokoto"
	t.Cleanup(func() { api, hitokoto = oldAPI, oldLine })
	log = &sentLog{now: time.Now}
	if err := log.open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	values := map[string]any{
		"key": "key-123", "region": 0, "domain": "mg.example.com",
		"from_address": "no-reply@mg.example.com", "sender_name": "评论提醒", "owner_mail": "owner@example.com",
		"notify_owner": true, "notify_guest": true, "notify_self": false,
		"owner_approved": true, "owner_waiting": true, "owner_spam": false,
		"title_owner": "[{site}]:《{title}》有新的评论", "title_guest": "[{site}]:您在《{title}》的评论被{action}",
		"guest_interval": 600, "site_hourly": 200, "source_hourly": 20,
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

type parentComment = map[string]any

// submitted is a comment_submitted event; parent may be nil.
func submitted(id int, status, mail, body string, parent parentComment, changes map[string]any) string {
	c := map[string]any{
		"id": id, "kind": "comment", "status": status, "author": "Guest <i>", "mail": mail, "url": "",
		"body": body, "ip": "203.0.113.5", "created_at": 1700000000,
		"permalink":        "https://blog.example.com/archives/7/#comment-" + jsonNumber(id),
		"by_target_author": false, "source": "ip:203.0.113.5",
	}
	for key, value := range changes {
		c[key] = value
	}
	event := map[string]any{
		"site": map[string]any{"title": "Test Site", "url": "https://blog.example.com/", "timezone": "Asia/Shanghai",
			"admin_comments_url": "https://blog.example.com/admin/manage/comments/"},
		"target":  map[string]any{"type": "post", "id": 7, "title": "Hello <World>", "url": "https://blog.example.com/archives/7/", "author_mail": "author@example.com"},
		"comment": c,
		"parent":  parent,
	}
	raw, _ := json.Marshal(event)
	return string(raw)
}

func jsonNumber(n int) string {
	raw, _ := json.Marshal(n)
	return string(raw)
}

func TestSettingsAreCheckedWithoutContactingMailGun(t *testing.T) {
	fake, handler := setup(t, map[string]any{"key": ""})
	if _, body := do(handler, "POST", "/hooks/admin_banner", "{}"); !strings.Contains(body, "尚未配置") {
		t.Fatalf("banner: %s", body)
	}
	check := func(changes string) string {
		_, body := do(handler, "POST", "/hooks/validate_settings",
			`{"settings":{"key":"k","domain":"mg.example.com","from_address":"no-reply@mg.example.com","owner_mail":"",`+changes+`"region":0}}`)
		return body
	}
	for changes, want := range map[string]string{
		`"from_address":"bad",`:        "请填写正确的发件人邮箱",
		`"domain":"bad domain",`:       "请填写正确的邮件域名",
		`"owner_mail":"x@",`:           "请填写正确的收件人邮箱",
		`"from_address":"",`:           "域名和发件人邮箱",
		`"domain":" mg.example.com ",`: "null",
	} {
		if got := check(changes); !strings.Contains(got, want) {
			t.Fatalf("%s: %s, want %s", changes, got, want)
		}
	}
	// Not configured: the event is skipped, nothing sent.
	if _, body := do(handler, "POST", "/events/comment_submitted", submitted(1, "approved", "a@example.com", "Hi", nil, nil)); !strings.Contains(body, "skipped") {
		t.Fatalf("unconfigured: %s", body)
	}
	if len(fake.sent) != 0 {
		t.Fatal("nothing is sent before MailGun is set up")
	}
	_, handler = setup(t, nil)
	if _, body := do(handler, "POST", "/hooks/admin_banner", "{}"); body != "null" {
		t.Fatalf("configured banner: %s", body)
	}
}

func TestOwnerAndVisitorEmailsAreRenderedAndSent(t *testing.T) {
	fake, handler := setup(t, nil)
	code, body := do(handler, "POST", "/events/comment_submitted",
		submitted(10, "approved", "reader@example.com", "First <b>comment</b>\nline", nil, nil))
	if code != 200 || body != `{"status":"done"}` {
		t.Fatalf("owner: %d %s", code, body)
	}
	owner := fake.sent[0]
	if owner.Get("to") != "owner@example.com" || owner.Get("from") != `"评论提醒" <no-reply@mg.example.com>` ||
		owner.Get("subject") != "[Test Site]:《Hello <World>》有新的评论" {
		t.Fatalf("owner headers: %v", owner)
	}
	for _, want := range []string{"First &lt;b&gt;comment&lt;/b&gt;<br>", "Hello &lt;World&gt;", "#comment-10",
		"/admin/manage/comments/", "Guest &lt;i&gt;", "2023-11-15 06:13:20 (UTC+08:00)", "通过"} {
		if !strings.Contains(owner.Get("html"), want) {
			t.Fatalf("owner html lacks %q", want)
		}
	}
	for _, field := range []string{"{site}", "{title}", "{author}", "{comment}", "{permaLink}", "{status}"} {
		if strings.Contains(owner.Get("html"), field) {
			t.Fatalf("owner html keeps %s", field)
		}
	}
	parent := parentComment{"id": 10, "status": "approved", "author": "Reader", "mail": "reader@example.com", "url": "", "body": "First <b>comment"}
	do(handler, "POST", "/events/comment_submitted", submitted(11, "approved", "other@example.com", "A reply {mail}", parent, nil))
	if len(fake.sent) != 3 {
		t.Fatalf("a reply goes to the owner and the visitor: %d", len(fake.sent))
	}
	guest := fake.sent[2]
	if guest.Get("to") != "reader@example.com" || guest.Get("subject") != "[Test Site]:您在《Hello <World>》的评论被回复" {
		t.Fatalf("guest headers: %v", guest)
	}
	for _, want := range []string{"{mail}", "一句话", "A reply", "First &lt;b&gt;comment"} {
		if !strings.Contains(guest.Get("html"), want) {
			t.Fatalf("guest html lacks %q", want)
		}
	}
	// Without an owner address the post's author is told.
	fake, handler = setup(t, map[string]any{"owner_mail": ""})
	do(handler, "POST", "/events/comment_submitted", submitted(12, "approved", "a@example.com", "Hi", nil, nil))
	if to := fake.sent[len(fake.sent)-1].Get("to"); to != "author@example.com" {
		t.Fatalf("author fallback: %s", to)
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

func TestLimitsSkipEmailsAndARetrySendsOnlyWhatIsMissing(t *testing.T) {
	fake, handler := setup(t, map[string]any{"notify_owner": false, "site_hourly": 2})
	parent := parentComment{"id": 1, "status": "approved", "author": "R", "mail": "reader@example.com", "body": "x"}
	do(handler, "POST", "/events/comment_submitted", submitted(2, "approved", "a@example.com", "one", parent, nil))
	_, body := do(handler, "POST", "/events/comment_submitted", submitted(3, "approved", "b@example.com", "two", parent, nil))
	if len(fake.sent) != 1 || !strings.Contains(body, "同一邮箱通知间隔内已发送过") {
		t.Fatalf("interval: %d %s", len(fake.sent), body)
	}
	parent["mail"] = "second@example.com"
	do(handler, "POST", "/events/comment_submitted", submitted(4, "approved", "c@example.com", "three", parent, nil))
	parent["mail"] = "third@example.com"
	_, body = do(handler, "POST", "/events/comment_submitted", submitted(5, "approved", "d@example.com", "four", parent, nil))
	if len(fake.sent) != 2 || !strings.Contains(body, "全站每小时发信额度已用尽") {
		t.Fatalf("site cap: %d %s", len(fake.sent), body)
	}
	// The same event again: already sent, so nothing more goes out.
	parent["mail"] = "reader@example.com"
	if _, body = do(handler, "POST", "/events/comment_submitted", submitted(2, "approved", "a@example.com", "one", parent, nil)); body != `{"status":"done"}` || len(fake.sent) != 2 {
		t.Fatalf("retry: %s %d", body, len(fake.sent))
	}
	// The log survives a restart.
	reopened := &sentLog{now: time.Now}
	if err := reopened.open(strings.TrimSuffix(log.path, "/sent.json")); err != nil || !reopened.has("test-site:2:guest:reader@example.com") {
		t.Fatalf("reopened: %v", err)
	}
}

func TestRefusalsFailForGoodAndOutagesAreRetried(t *testing.T) {
	fake, handler := setup(t, map[string]any{"key": "  key-123\n", "region": 1})
	fake.status = 503
	if code, _ := do(handler, "POST", "/events/comment_submitted", submitted(1, "approved", "a@example.com", "x", nil, nil)); code != 503 {
		t.Fatalf("outage: %d", code)
	}
	fake.status = 401
	code, body := do(handler, "POST", "/events/comment_submitted", submitted(1, "approved", "a@example.com", "x", nil, nil))
	if code != 422 || !strings.Contains(body, "MailGun 拒绝发送（HTTP 401）：Forbidden") {
		t.Fatalf("refused: %d %s", code, body)
	}
	// Pasted whitespace is ignored and the EU region is used.
	if want := "Basic " + base64.StdEncoding.EncodeToString([]byte("api:key-123")); fake.auth[0] != want {
		t.Fatalf("auth: %s", fake.auth[0])
	}
	if !strings.HasSuffix(fake.paths[0], "/eu/mg.example.com/messages") {
		t.Fatalf("path: %s", fake.paths[0])
	}
}

func TestTheFormsSettingsAreTriedInTestMode(t *testing.T) {
	fake, handler := setup(t, nil)
	try := func(changes string) string {
		_, body := do(handler, "POST", "/hooks/test_settings",
			`{"settings":{"key":" key-9 ","region":1,"domain":"mg.example.com","from_address":"no-reply@mg.example.com","owner_mail":"",`+changes+`"sender_name":"x"}}`)
		return body
	}
	if got := try(""); !strings.Contains(got, `"type":"success"`) || !strings.Contains(got, "测试模式，未投递") {
		t.Fatalf("success: %s", got)
	}
	tried := fake.sent[0]
	if tried.Get("o:testmode") != "yes" || tried.Get("to") != "no-reply@mg.example.com" {
		t.Fatalf("try-out: %v", tried)
	}
	// The form's values, not the saved ones: its key, its region.
	if want := "Basic " + base64.StdEncoding.EncodeToString([]byte("api:key-9")); fake.auth[0] != want || !strings.HasSuffix(fake.paths[0], "/eu/mg.example.com/messages") {
		t.Fatalf("form values: %s %s", fake.auth[0], fake.paths[0])
	}
	if got := try(`"key":"",`); !strings.Contains(got, "请先填写 MailGun 密钥") {
		t.Fatalf("unconfigured: %s", got)
	}
	if got := try(`"from_address":"bad",`); !strings.Contains(got, "请填写正确的发件人邮箱") {
		t.Fatalf("format: %s", got)
	}
	fake.status = 401
	if got := try(""); !strings.Contains(got, `"type":"error"`) || !strings.Contains(got, "MailGun 拒绝了测试邮件（HTTP 401）：Forbidden") {
		t.Fatalf("refused: %s", got)
	}
	fake.status = 503
	if got := try(""); !strings.Contains(got, "MailGun 暂时不可用（HTTP 503）") {
		t.Fatalf("outage: %s", got)
	}
	// Ordinary emails are never sent in test mode.
	fake.status = 200
	do(handler, "POST", "/events/comment_submitted", submitted(1, "approved", "a@example.com", "x", nil, nil))
	if last := fake.sent[len(fake.sent)-1]; last.Has("o:testmode") {
		t.Fatalf("real email in test mode: %v", last)
	}
}

func TestDeliveryIdentityIsIndependentOfCommentAndSite(t *testing.T) {
	fake, handler := setup(t, map[string]any{"notify_guest": false})
	send := func(id, site string) {
		request := httptest.NewRequest("POST", "/events/comment_submitted", strings.NewReader(submitted(123, "approved", "a@example.com", "Same comment", nil, nil)))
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

func TestAHeldReplyNotifiesTheVisitorOnceItIsApproved(t *testing.T) {
	fake, h := setup(t, nil)
	count := func() int {
		return len(fake.sent)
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
	if to := fake.sent[len(fake.sent)-1].Get("to"); to != "reader@example.com" {
		t.Fatalf("recipient %s", to)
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
	// Off unless asked for: Typecho never sent such a notice.
	fake, h := setup(t, nil)
	edited(t, h, "30", "approved", false)
	if len(fake.sent) != 0 {
		t.Fatalf("sent while off: %d", len(fake.sent))
	}
	fake, h = setup(t, map[string]any{"notify_edited": true})
	edited(t, h, "31", "approved", false)
	if len(fake.sent) != 1 {
		t.Fatalf("sent %d", len(fake.sent))
	}
	mail := fake.sent[0]
	if mail.Get("to") != "ann@example.com" || mail.Get("subject") != "[Test Site]:您在《Hello <World>》的评论被修改" {
		t.Fatalf("to %q subject %q", mail.Get("to"), mail.Get("subject"))
	}
	html := mail.Get("html")
	for _, want := range []string{"修改前：", "old words", "修改后：", "new &lt;b&gt;text&lt;/b&gt;", "的评论已被修改"} {
		if !strings.Contains(html, want) {
			t.Fatalf("html lacks %q", want)
		}
	}
	// The editor's account name may be the one it signs in with.
	if strings.Contains(html, "admin-login") || strings.Contains(html, "{") {
		t.Fatalf("html shows the editor or an unfilled field")
	}
	// A waiting comment's address nobody has looked at; an author editing their own words knows.
	edited(t, h, "32", "waiting", false)
	edited(t, h, "33", "approved", true)
	// A second edit within the interval is held back, but a reply notice to the same address is not.
	edited(t, h, "34", "approved", false)
	if len(fake.sent) != 1 {
		t.Fatalf("sent %d after waiting, own and repeated edits", len(fake.sent))
	}
	parent := parentComment{"id": 5, "status": "approved", "author": "Ann", "mail": "ann@example.com", "body": "x"}
	if code, body := do(h, "POST", "/events/comment_submitted", submitted(6, "approved", "bob@example.com", "reply", parent, nil)); code != 200 {
		t.Fatalf("reply %d %s", code, body)
	}
	if got := fake.sent[len(fake.sent)-1].Get("to"); got != "ann@example.com" || len(fake.sent) != 3 {
		t.Fatalf("after the reply: %d emails, last to %s", len(fake.sent), got)
	}
}

func TestActionNamesWhatHappenedInEverySubject(t *testing.T) {
	fake, h := setup(t, map[string]any{"title_owner": "[{site}]:《{title}》有{action}", "title_guest": "您在《{title}》的评论有了{action}"})
	parent := parentComment{"id": 40, "status": "approved", "author": "Reader", "mail": "reader@example.com", "url": "", "body": "First"}
	do(h, "POST", "/events/comment_submitted", submitted(41, "approved", "other@example.com", "A reply", parent, nil))
	if len(fake.sent) != 2 {
		t.Fatalf("sent %d", len(fake.sent))
	}
	if got := fake.sent[0].Get("subject"); got != "[Test Site]:《Hello <World>》有新评论" {
		t.Fatalf("owner subject %q", got)
	}
	if got := fake.sent[1].Get("subject"); got != "您在《Hello <World>》的评论有了回复" {
		t.Fatalf("guest subject %q", got)
	}
}

func TestHooksSpeakTheAdminConsolesLanguage(t *testing.T) {
	_, handler := setup(t, map[string]any{"key": ""})
	for locale, want := range map[string]string{
		`"locale":"zh-TW",`: "Comment2MailGun 尚未設定 MailGun 金鑰、網域和寄件者，留言通知不會寄送",
		`"locale":"zh-HK",`: "Comment2MailGun 尚未配置 MailGun 密鑰、網域和寄件人，評論提醒不會發送",
		`"locale":"en",`:    "Comment2MailGun 尚未配置 MailGun 密钥、域名和发件人，评论提醒不会发送",
		``:                  "Comment2MailGun 尚未配置 MailGun 密钥、域名和发件人，评论提醒不会发送",
	} {
		if _, body := do(handler, "POST", "/hooks/admin_banner", "{"+strings.TrimSuffix(locale, ",")+"}"); !strings.Contains(body, want) {
			t.Fatalf("banner %s: %s", locale, body)
		}
	}
	validate := func(locale string) string {
		_, body := do(handler, "POST", "/hooks/validate_settings",
			`{`+locale+`"settings":{"key":"k","domain":"mg.example.com","from_address":"bad","owner_mail":"","region":0}}`)
		return body
	}
	for locale, want := range map[string]string{
		`"locale":"zh-SG",`: "请填写正确的发件人电邮",
		`"locale":"zh-HK",`: "請填寫正確的寄件人電郵地址",
		`"locale":"zh-TW",`: "請填寫正確的寄件者電子郵件",
		``:                  "请填写正确的发件人邮箱",
	} {
		if got := validate(locale); !strings.Contains(got, want) {
			t.Fatalf("validate %s: %s", locale, got)
		}
	}
	_, body := do(handler, "POST", "/hooks/test_settings", `{"locale":"zh-TW","settings":{"key":"","domain":"","from_address":"","owner_mail":"","region":0}}`)
	if !strings.Contains(body, "請先填寫 MailGun 金鑰") {
		t.Fatalf("test_settings: %s", body)
	}
}
