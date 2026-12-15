// Comment2SMTP delivers comment notifications through a TLS-protected SMTP server.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	_ "time/tzdata"

	"iecho.local/plugins/sdk"
)

type settings struct {
	Authenticate  bool   `json:"authenticate"`
	Host          string `json:"host"`
	Port          int    `json:"port"`
	Security      int    `json:"security"`
	Username      string `json:"username"`
	Password      string `json:"password"`
	FromAddress   string `json:"from_address"`
	SenderName    string `json:"sender_name"`
	OwnerMail     string `json:"owner_mail"`
	NotifyOwner   bool   `json:"notify_owner"`
	NotifyGuest   bool   `json:"notify_guest"`
	NotifyEdited  bool   `json:"notify_edited"`
	NotifySelf    bool   `json:"notify_self"`
	OwnerApproved bool   `json:"owner_approved"`
	OwnerWaiting  bool   `json:"owner_waiting"`
	OwnerSpam     bool   `json:"owner_spam"`
	Language      int    `json:"language"`
	TitleOwner    string `json:"title_owner"`
	TitleGuest    string `json:"title_guest"`
	GuestInterval int    `json:"guest_interval"`
	SiteHourly    int    `json:"site_hourly"`
	SourceHourly  int    `json:"source_hourly"`
}

var (
	current   atomic.Pointer[settings]
	domain    = regexp.MustCompile(`(?i)^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	plain     = regexp.MustCompile(`^[^@\s<>()",;:\\\[\]]+@[^@\s<>()",;:\\\[\]]+\.[^@\s<>()",;:\\\[\]]+$`)
	hostLabel = regexp.MustCompile(`(?i)^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
)

func read(raw json.RawMessage) (*settings, error) {
	s := settings{Port: 587, Authenticate: true}
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, errors.New("设置格式无效")
	}
	for _, p := range []*string{&s.Host, &s.Username, &s.FromAddress, &s.OwnerMail, &s.SenderName} {
		*p = strings.TrimSpace(*p)
	}
	// Passwords are deliberately not trimmed: leading/trailing spaces may be significant.
	return &s, nil
}
func validMail(value string) bool {
	if len(value) > 254 || !plain.MatchString(value) {
		return false
	}
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value && domain.MatchString(value[strings.LastIndexByte(value, '@')+1:])
}
func validHost(host string) bool {
	if len(host) > 253 || host == "" {
		return false
	}
	if net.ParseIP(host) != nil {
		return true
	}
	for _, label := range strings.Split(host, ".") {
		if !hostLabel.MatchString(label) {
			return false
		}
	}
	return true
}
func (s *settings) configured() bool {
	return s != nil && s.Host != "" && validMail(s.FromAddress) && check(s) == ""
}
func check(s *settings) string {
	if s.Host != "" && !validHost(s.Host) {
		return "SMTP 服务器只填写主机名或 IP，不含协议、端口或路径"
	}
	if s.Port < 1 || s.Port > 65535 {
		return "SMTP 端口必须在 1 至 65535 之间"
	}
	if s.Security != 0 && s.Security != 1 {
		return "请选择 STARTTLS 或隐式 TLS"
	}
	for _, f := range []struct{ value, label string }{{s.FromAddress, "发件人邮箱"}, {s.OwnerMail, "收件人邮箱"}} {
		if f.value != "" && !validMail(f.value) {
			return "请填写正确的" + f.label
		}
	}
	for _, v := range []string{s.Username, s.Password, s.SenderName} {
		if strings.ContainsAny(v, "\r\n\x00") {
			return "认证信息和发件人显示名不能包含换行或空字符"
		}
	}
	if s.Authenticate && ((s.Username == "") != (s.Password == "") || (s.Host != "" && s.Username == "")) {
		return "开启 SMTP 认证时需要同时填写用户名和密码"
	}
	if s.Host != "" && s.FromAddress == "" {
		return "填写 SMTP 服务器后，还需要填写发件人邮箱"
	}
	if s.GuestInterval < 0 || s.GuestInterval > 86400 || s.SiteHourly < 0 || s.SiteHourly > 100000 || s.SourceHourly < 0 || s.SourceHourly > 100000 {
		return "发信限额超出允许范围"
	}
	return ""
}
func configure(raw json.RawMessage) error {
	s, err := read(raw)
	if err != nil {
		return err
	}
	if message := check(s); message != "" {
		return errors.New(message)
	}
	current.Store(s)
	return nil
}
func formSettings(payload json.RawMessage) (*settings, error) {
	var request struct {
		Settings json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal(payload, &request); err != nil {
		return nil, errors.New("设置格式无效")
	}
	return read(request.Settings)
}
func validateSettings(ctx context.Context, payload json.RawMessage) (any, error) {
	s, err := formSettings(payload)
	if err != nil {
		return nil, err
	}
	if message := check(s); message != "" {
		return map[string]string{"error": message}, nil
	}
	return nil, nil
}
func testSettings(ctx context.Context, payload json.RawMessage) (any, error) {
	s, err := formSettings(payload)
	if err != nil {
		return nil, err
	}
	result := func(kind, text string) map[string]string { return map[string]string{"type": kind, "text": text} }
	if message := check(s); message != "" {
		return result("error", message), nil
	}
	if !s.configured() {
		return result("error", "请先填写 SMTP 服务器和发件人邮箱"), nil
	}
	if err := probe(ctx, s); err != nil {
		return result("error", err.Error()), nil
	}
	return result("success", "SMTP 连接、TLS 和认证检查通过（未发送邮件）；实际投递还受发件权限和收件人策略影响"), nil
}
func adminBanner(ctx context.Context, payload json.RawMessage) (any, error) {
	if current.Load().configured() {
		return nil, nil
	}
	return map[string]string{"type": "warning", "text": "Comment2SMTP 尚未配置 SMTP 服务器和发件人，评论提醒不会发送", "action": "前往设置"}, nil
}

// event is comment_submitted, comment_status_changed or comment_edited as the backend sends it (docs/PLUGINS.md in the iEcho repository).
type event struct {
	Site struct {
		Title            string `json:"title"`
		URL              string `json:"url"`
		Timezone         string `json:"timezone"`
		AdminCommentsURL string `json:"admin_comments_url"`
	} `json:"site"`
	Target struct {
		Title      string `json:"title"`
		AuthorMail string `json:"author_mail"`
	} `json:"target"`
	Comment struct {
		comment
		Kind           string `json:"kind"`
		IP             string `json:"ip"`
		CreatedAt      int64  `json:"created_at"`
		Permalink      string `json:"permalink"`
		ByTargetAuthor bool   `json:"by_target_author"`
		Source         string `json:"source"`
	} `json:"comment"`
	Parent *comment `json:"parent"`
	// Before is the old status in comment_status_changed, and empty in comment_submitted.
	Before string `json:"before"`
	// Previous is the old text in comment_edited, and nil in the others.
	Previous *struct {
		Body string `json:"body"`
	} `json:"previous"`
	// Editor is who edited the comment in comment_edited; nil when the backend could not tell.
	Editor *struct {
		ByCommentAuthor bool `json:"by_comment_author"`
	} `json:"editor"`
}

type comment struct {
	ID     int64  `json:"id"`
	Status string `json:"status"`
	Author string `json:"author"`
	Mail   string `json:"mail"`
	Body   string `json:"body"`
	// Language is the browser language the comment was written in (en, zh-CN, zh-HK, zh-SG
	// or zh-TW); empty when unknown, and absent before iEcho 2.3.0.
	Language string `json:"language"`
}

// An email to send: to the owner, to the visitor replied to, or to the one whose comment was edited.
type delivery struct {
	Kind   string
	To     string
	Source string
}

func sameMail(first, second string) bool {
	first, second = strings.TrimSpace(first), strings.TrimSpace(second)
	return first != "" && second != "" && strings.EqualFold(first, second)
}

// recipients is the original's rules: who hears about this comment.
func recipients(s *settings, e *event) []delivery {
	if e.Previous != nil {
		return editedRecipients(s, e)
	}
	c := e.Comment
	var out []delivery
	wanted := map[string]bool{"approved": s.OwnerApproved, "waiting": s.OwnerWaiting, "spam": s.OwnerSpam}
	// The owner heard of the comment when it was submitted, and is the one moderating it.
	if s.NotifyOwner && e.Before == "" && wanted[c.Status] {
		owner := s.OwnerMail
		if owner == "" {
			owner = e.Target.AuthorMail
		}
		// Only an account signed in as the author counts as the owner: a visitor typing the
		// owner's address must not silence the owner's notification.
		if validMail(owner) && (!c.ByTargetAuthor || s.NotifySelf) {
			out = append(out, delivery{Kind: "owner", To: owner})
		}
	}
	// Waiting or spam comments carry addresses nobody has looked at.
	if p := e.Parent; s.NotifyGuest && p != nil && c.Status == "approved" && p.Status == "approved" &&
		validMail(p.Mail) && (!sameMail(c.Mail, p.Mail) || s.NotifySelf) {
		out = append(out, delivery{Kind: "guest", To: p.Mail, Source: c.Source})
	}
	return out
}

// editedRecipients is who hears that a comment's text was edited: its author, about an
// approved comment someone else changed. Waiting or spam comments carry addresses nobody has
// looked at.
func editedRecipients(s *settings, e *event) []delivery {
	c := e.Comment
	if !s.NotifyEdited || c.Status != "approved" || !validMail(c.Mail) ||
		(e.Editor != nil && e.Editor.ByCommentAuthor) {
		return nil
	}
	return []delivery{{Kind: "edited", To: c.Mail}}
}

// commentEvent sends what is due and not yet sent: a retry skips the emails that went out.
var deliveryMu sync.Mutex

func commentEvent(ctx context.Context, payload json.RawMessage) error {
	deliveryMu.Lock()
	defer deliveryMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	s := current.Load()
	if !s.configured() {
		return sdk.Skip("未配置 SMTP")
	}
	var e event
	if err := json.Unmarshal(payload, &e); err != nil {
		return sdk.Fail("事件格式无效：" + err.Error())
	}
	if e.Comment.Kind != "comment" {
		return sdk.Skip("引用不发送提醒")
	}
	due := recipients(s, &e)
	if len(due) == 0 {
		return sdk.Skip("没有需要通知的人")
	}
	identity, err := sdk.DeliveryKey(ctx)
	if err != nil {
		return sdk.Fail(err.Error())
	}
	info, _ := sdk.EventMetadata(ctx)
	var skipped []string
	sent := 0
	for _, d := range due {
		key := identity + ":" + d.Kind + ":" + strings.ToLower(d.To)
		// A reply held again and passed again is a new event, but not a new reply.
		reply := ""
		if d.Kind == "guest" {
			reply = fmt.Sprintf("%s:%d:%s", info.SiteID, e.Comment.ID, strings.ToLower(d.To))
		}
		if log.has(key) || (e.Before != "" && log.answered(reply)) {
			continue
		}
		if reason := log.limited(s, d); reason != "" {
			skipped = append(skipped, reason)
			continue
		}
		if err := send(ctx, s, &e, d); err != nil {
			return err
		}
		if err := log.add(entry{Key: key, Reply: reply, Kind: d.Kind, To: d.To, Source: d.Source}); err != nil {
			sdk.Logger().Warn("could not record a sent email", "error", err)
		}
		sent++
	}
	if sent == 0 && len(skipped) > 0 {
		return sdk.Skip(strings.Join(skipped, "；"))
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
			"comment_submitted":      commentEvent,
			"comment_status_changed": commentEvent,
			"comment_edited":         commentEvent,
		},
	}
}

func main() {
	if err := log.open(sdk.DataDir()); err != nil {
		sdk.Logger().Error("cannot open SMTP delivery receipts", "error", err)
		os.Exit(1)
	}
	sdk.Main(plugin())
}
