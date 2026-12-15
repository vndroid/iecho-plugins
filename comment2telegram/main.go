// Comment2Telegram sends each new comment to a Telegram chat through a bot (the Bot API's
// sendMessage), as a MarkdownV2 message:
//
//	*新评论* · [Post title](https://…/#comment-12)
//	*Username:* Ann
//	*E-mail:* ann@example.com
//	*Comment:* Nice post!
//
// Comments arrive as comment_submitted events from the backend's task queue, which retries
// them while Telegram or this program cannot be reached; a comment already sent is not sent
// again (sent.go). When asked for, it also tells of a comment moved between approved, waiting
// and spam (comment_status_changed) and of a comment's text edited (comment_edited).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"iecho.local/plugins/sdk"
)

type settings struct {
	BotToken       string `json:"bot_token"`
	ChatID         string `json:"chat_id"`
	ThreadID       int64  `json:"thread_id"`
	NotifyApproved bool   `json:"notify_approved"`
	NotifyWaiting  bool   `json:"notify_waiting"`
	NotifySpam     bool   `json:"notify_spam"`
	NotifySelf     bool   `json:"notify_self"`
	NotifyStatus   bool   `json:"notify_status"`
	NotifyEdited   bool   `json:"notify_edited"`
	Silent         bool   `json:"silent"`
	APIBase        string `json:"api_base"`
	Proxy          string `json:"proxy"`
}

var (
	current atomic.Pointer[settings]
	token   = regexp.MustCompile(`^[0-9]{3,20}:[A-Za-z0-9_-]{20,80}$`)
	chat    = regexp.MustCompile(`^(-?[0-9]{1,20}|@[A-Za-z][A-Za-z0-9_]{3,31})$`)
)

// read decodes settings, with pasted whitespace removed.
func read(raw json.RawMessage) (*settings, error) {
	var s settings
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	for _, field := range []*string{&s.BotToken, &s.ChatID, &s.APIBase, &s.Proxy} {
		*field = strings.TrimSpace(*field)
	}
	s.APIBase = strings.TrimRight(s.APIBase, "/")
	if s.APIBase == "" {
		s.APIBase = "https://api.telegram.org"
	}
	return &s, nil
}

func configure(raw json.RawMessage) error {
	s, err := read(raw)
	if err != nil {
		return err
	}
	current.Store(s)
	return nil
}

func (s *settings) configured() bool {
	return s != nil && token.MatchString(s.BotToken) && chat.MatchString(s.ChatID)
}

func validURL(value string, schemes ...string) bool {
	parts, err := url.Parse(value)
	if err != nil || parts.Host == "" {
		return false
	}
	for _, scheme := range schemes {
		if parts.Scheme == scheme {
			return true
		}
	}
	return false
}

// check is what saving requires: the formats only; 测试配置 tries the bot itself.
func check(s *settings) string {
	switch {
	case s.BotToken != "" && !token.MatchString(s.BotToken):
		return "机器人 Token 的格式不对，应形如 123456789:AAH…"
	case s.ChatID != "" && !chat.MatchString(s.ChatID):
		return "Chat ID 应为数字 id（群组以 - 开头）或 @用户名"
	case s.BotToken != "" && s.ChatID == "":
		return "填写机器人 Token 后，还需要填写 Chat ID"
	case !validURL(s.APIBase, "https", "http"):
		return "API 地址应为 http 或 https 地址"
	case s.Proxy != "" && !validURL(s.Proxy, "http", "https", "socks5", "socks5h"):
		return "代理应为 http://、https:// 或 socks5:// 开头的地址"
	}
	return ""
}

func settingsOf(payload json.RawMessage) (*settings, error) {
	var request struct {
		Settings json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal(payload, &request); err != nil {
		return nil, err
	}
	return read(request.Settings)
}

func validateSettings(ctx context.Context, payload json.RawMessage) (any, error) {
	s, err := settingsOf(payload)
	if err != nil {
		return nil, err
	}
	if message := check(s); message != "" {
		return map[string]string{"error": message}, nil
	}
	return nil, nil
}

// testSettings checks the token (getMe) and sends a silent test message to the chat, so the
// bot's right to post there is tried too, with the form's unsaved settings.
func testSettings(ctx context.Context, payload json.RawMessage) (any, error) {
	s, err := settingsOf(payload)
	if err != nil {
		return nil, err
	}
	result := func(kind, text string) map[string]string { return map[string]string{"type": kind, "text": text} }
	if message := check(s); message != "" {
		return result("error", message), nil
	}
	if !s.configured() {
		return result("error", "请先填写机器人 Token 和 Chat ID"), nil
	}
	bot, err := getMe(ctx, s)
	if err != nil {
		return result("error", "测试失败："+err.Error()), nil
	}
	// Use the real comment renderer so the preview always follows the notification template.
	var preview event
	preview.Target.Title = "测试文章"
	preview.Comment.ID = 1
	preview.Comment.Kind = "comment"
	preview.Comment.Status = "approved"
	preview.Comment.Author = "测试用户"
	preview.Comment.Mail = "test@example.com"
	preview.Comment.Body = "这是一条测试评论，用于预览评论提醒模板。"
	preview.Comment.Permalink = "https://example.com/archives/test.html#comment-1"
	if err := sendMessage(ctx, s, message(&preview), true); err != nil {
		return result("error", fmt.Sprintf("机器人 @%s 无法向 %s 发消息：%s", bot, s.ChatID, err.Error())), nil
	}
	return result("success", fmt.Sprintf("Telegram 测试通过：机器人 @%s 已向 %s 发送一条测试消息", bot, s.ChatID)), nil
}

func adminBanner(ctx context.Context, payload json.RawMessage) (any, error) {
	if current.Load().configured() {
		return nil, nil
	}
	return map[string]string{
		"type":   "warning",
		"text":   "Comment2Telegram 尚未配置机器人 Token 和 Chat ID，新评论不会推送",
		"action": "前往设置",
	}, nil
}

// event is the part of comment_submitted, comment_status_changed and comment_edited this
// plugin uses (docs/PLUGINS.md in the iEcho repository).
type event struct {
	Target struct {
		Title string `json:"title"`
	} `json:"target"`
	Comment struct {
		ID             int64  `json:"id"`
		Kind           string `json:"kind"`
		Status         string `json:"status"`
		Author         string `json:"author"`
		Mail           string `json:"mail"`
		Body           string `json:"body"`
		Permalink      string `json:"permalink"`
		ByTargetAuthor bool   `json:"by_target_author"`
	} `json:"comment"`
	Parent *struct {
		Author string `json:"author"`
	} `json:"parent"`
	// Before is the old status in comment_status_changed.
	Before string `json:"before"`
	// Previous is the old text and Editor who changed it, in comment_edited.
	Previous *struct {
		Body string `json:"body"`
	} `json:"previous"`
	Editor *struct {
		Name string `json:"name"`
	} `json:"editor"`
}

// wanted says why this comment is not sent, or "". A status change or an edit has its own
// switch; the status and self switches are about new comments.
func wanted(s *settings, e *event) string {
	c := e.Comment
	switch {
	case c.Kind != "comment":
		return "引用不推送"
	case e.Previous != nil && !s.NotifyEdited:
		return "评论修改不推送"
	case e.Before != "" && !s.NotifyStatus:
		return "评论状态变化不推送"
	case e.Previous != nil || e.Before != "":
		return ""
	}
	statuses := map[string]bool{"approved": s.NotifyApproved, "waiting": s.NotifyWaiting, "spam": s.NotifySpam}
	switch {
	case c.Kind != "comment":
		return "引用不推送"
	case !statuses[c.Status]:
		return "该状态的评论不推送"
	case c.ByTargetAuthor && !s.NotifySelf:
		return "博主自己的评论不推送"
	}
	return ""
}

var deliveryMu sync.Mutex

func commentSubmitted(ctx context.Context, payload json.RawMessage) error {
	deliveryMu.Lock()
	defer deliveryMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	s := current.Load()
	if !s.configured() {
		return sdk.Skip("未配置机器人 Token 和 Chat ID")
	}
	var e event
	if err := json.Unmarshal(payload, &e); err != nil {
		return sdk.Fail("事件格式无效：" + err.Error())
	}
	if reason := wanted(s, &e); reason != "" {
		return sdk.Skip(reason)
	}
	key, err := sdk.DeliveryKey(ctx)
	if err != nil {
		return sdk.Fail(err.Error())
	}
	if log.has(key) {
		return nil
	}
	if err := sendMessage(ctx, s, message(&e), s.Silent); err != nil {
		var refused *refusal
		if errors.As(err, &refused) {
			return sdk.Fail(err.Error())
		}
		return err
	}
	if err := log.add(key); err != nil {
		sdk.Logger().Warn("could not record a sent message", "error", err)
	}
	return nil
}

func plugin() sdk.Plugin {
	return sdk.Plugin{
		Configure: configure,
		Hooks: map[string]sdk.Hook{
			"admin_banner":      adminBanner,
			"validate_settings": validateSettings,
			"test_settings":     testSettings,
		},
		Events: map[string]sdk.Event{
			"comment_submitted":      commentSubmitted,
			"comment_status_changed": commentSubmitted,
			"comment_edited":         commentSubmitted,
		},
	}
}

func main() {
	if err := log.open(sdk.DataDir()); err != nil && !errors.Is(err, errNoDir) {
		sdk.Logger().Warn("sent messages are not remembered across restarts", "error", err)
	}
	sdk.Main(plugin())
}
