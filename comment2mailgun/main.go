// Comment2MailGun emails the site owner about new comments and visitors about replies to
// theirs, through MailGun. Ported from the Typecho Comment2MailGun plugin (1.4.0) with its two
// HTML templates, by way of the iEcho feature it replaces.
//
// Each new comment arrives as a comment_submitted event from the backend's task queue, which
// retries it while MailGun or this program cannot be reached. The original's optional limits
// are always on: one reply email per address per interval, a site-wide hourly cap and an
// hourly cap per sender, counted from the emails MailGun accepted (sent.go).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	_ "time/tzdata" // the site's time zone, in an image without zone files

	"iecho.local/plugins/sdk"
)

type settings struct {
	Key           string `json:"key"`
	Region        int    `json:"region"`
	Domain        string `json:"domain"`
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
	current atomic.Pointer[settings]
	domain  = regexp.MustCompile(`(?i)^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	plain   = regexp.MustCompile(`^[^@\s<>()",;:\\\[\]]+@[^@\s<>()",;:\\\[\]]+\.[^@\s<>()",;:\\\[\]]+$`)
)

// read decodes settings, with pasted whitespace removed: a stray space or newline breaks the
// key, and a subject of only spaces is an empty one, which means the default.
func read(raw json.RawMessage) (*settings, error) {
	var s settings
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	for _, field := range []*string{&s.Key, &s.Domain, &s.FromAddress, &s.OwnerMail, &s.SenderName, &s.TitleOwner, &s.TitleGuest} {
		*field = strings.TrimSpace(*field)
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

func validMail(value string) bool {
	if len(value) > 254 || !plain.MatchString(value) {
		return false
	}
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value && domain.MatchString(value[strings.LastIndexByte(value, '@')+1:])
}

func (s *settings) configured() bool {
	return s != nil && s.Key != "" && domain.MatchString(s.Domain) && validMail(s.FromAddress)
}

// check is the original form's rules: formats only, saving never contacts MailGun. A wrong
// key shows up when the first email fails.
func check(s *settings, t adminText) string {
	for _, field := range []struct{ value, label string }{
		{s.FromAddress, t.fromAddress}, {s.OwnerMail, t.ownerMail},
	} {
		if field.value != "" && !validMail(field.value) {
			return t.valid + field.label
		}
	}
	if s.Domain != "" && !domain.MatchString(s.Domain) {
		return t.domain
	}
	if s.Key != "" && (s.Domain == "" || s.FromAddress == "") {
		return t.keyNeeds
	}
	return ""
}

func validateSettings(ctx context.Context, payload json.RawMessage) (any, error) {
	var request struct {
		Settings json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal(payload, &request); err != nil {
		return nil, err
	}
	s, err := read(request.Settings)
	if err != nil {
		return nil, err
	}
	if message := check(s, hookText(payload)); message != "" {
		return map[string]string{"error": message}, nil
	}
	return nil, nil
}

// testSettings tries the settings in the form, unsaved: a message in MailGun's test mode
// (o:testmode), which MailGun takes as usual but does not deliver, to the owner's address or,
// without one, the sender's.
func testSettings(ctx context.Context, payload json.RawMessage) (any, error) {
	var request struct {
		Settings json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal(payload, &request); err != nil {
		return nil, err
	}
	s, err := read(request.Settings)
	if err != nil {
		return nil, err
	}
	t := hookText(payload)
	result := func(kind, text string) map[string]string { return map[string]string{"type": kind, "text": text} }
	if message := check(s, t); message != "" {
		return result("error", message), nil
	}
	if !s.configured() {
		return result("error", t.needSettings), nil
	}
	to := s.OwnerMail
	if to == "" {
		to = s.FromAddress
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	status, text, err := post(ctx, s, url.Values{
		"from":       {s.FromAddress},
		"to":         {to},
		"subject":    {"Comment2MailGun 测试"},
		"text":       {"MailGun 测试模式下发送，不会投递。"},
		"o:testmode": {"yes"},
	})
	var lost *unreachable
	switch {
	case errors.As(err, &lost):
		return result("error", t.testFailed+t.unreachable+lost.err.Error()), nil
	case err != nil:
		return result("error", t.testFailed+err.Error()), nil
	case status >= 200 && status < 300:
		return result("success", t.passed), nil
	case refused(status):
		return result("error", fmt.Sprintf(t.refused, status, text)), nil
	default:
		return result("error", fmt.Sprintf(t.unavailable, status, text)), nil
	}
}

// adminBanner asks for the MailGun settings; failed emails the backend reports itself.
func adminBanner(ctx context.Context, payload json.RawMessage) (any, error) {
	if current.Load().configured() {
		return nil, nil
	}
	t := hookText(payload)
	return map[string]string{"type": "warning", "text": t.banner, "action": t.bannerAction}, nil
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
		return sdk.Skip("未配置 MailGun")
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
		key := identity + ":" + d.Kind + ":" + d.To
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
	if err := log.open(sdk.DataDir()); err != nil && !errors.Is(err, errNoDir) {
		sdk.Logger().Warn("sent emails are not remembered across restarts", "error", err)
	}
	sdk.Main(plugin())
}
