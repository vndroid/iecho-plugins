package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"iecho.local/plugins/sdk"
)

//go:embed templates
var templates embed.FS

var (
	// The API of each "账户区域" choice: the US region, then the EU one.
	api      = []string{"https://api.mailgun.net/v3", "https://api.eu.mailgun.net/v3"}
	hitokoto = "https://international.v1.hitokoto.cn/"
	client   = &http.Client{Timeout: 15 * time.Second}
	field    = regexp.MustCompile(`\{(\w+)\}`)
	// timeLayout is {time}: the site's local time with its UTC offset, such as 2026-12-15 21:32:53 (UTC+08:00).
	timeLayout = "2006-01-02 15:04:05 (UTC-07:00)"
)

func escapeText(value string) string {
	return strings.ReplaceAll(html.EscapeString(value), "\n", "<br>\n")
}

func escapeURL(value string) string {
	value = strings.TrimSpace(value)
	parts, err := url.Parse(value)
	if err != nil || (parts.Scheme != "http" && parts.Scheme != "https") || parts.Host == "" {
		return "#"
	}
	return html.EscapeString(value)
}

func escapeMail(value string) string {
	if !validMail(value) {
		return ""
	}
	return html.EscapeString(value)
}

// fill replaces {name} in one pass: a nickname such as {mail} must not pull in another field.
func fill(text string, values map[string]string) string {
	return field.ReplaceAllStringFunc(text, func(match string) string {
		if value, ok := values[match[1:len(match)-1]]; ok {
			return value
		}
		return match
	})
}

// line is a random sentence for the visitor template, as the original adds; empty on failure.
func line(ctx context.Context) (string, string) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, hitokoto, nil)
	resp, err := client.Do(req)
	if err != nil {
		return "", ""
	}
	defer resp.Body.Close()
	var body struct {
		Hitokoto string `json:"hitokoto"`
		From     string `json:"from"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 16384)).Decode(&body) != nil {
		return "", ""
	}
	return body.Hitokoto, body.From
}

// message is the subject and HTML body of one email.
func message(ctx context.Context, s *settings, e *event, d delivery) (string, string, error) {
	zone, err := time.LoadLocation(e.Site.Timezone)
	if err != nil {
		zone = time.UTC
	}
	c := e.Comment
	tag := emailLanguage(s, e, d)
	w := vocabulary[tag]
	values := map[string]string{
		"banner":      banner,
		"site":        html.EscapeString(e.Site.Title),
		"siteUrl":     escapeURL(e.Site.URL),
		"title":       html.EscapeString(e.Target.Title),
		"author":      html.EscapeString(c.Author),
		"mail":        escapeMail(c.Mail),
		"permaLink":   escapeURL(c.Permalink),
		"currentYear": strconv.Itoa(time.Now().In(zone).Year()),
		"time":        time.Unix(c.CreatedAt, 0).In(zone).Format(timeLayout),
	}
	name := "owner.html"
	text, from := "", ""
	if d.Kind != "owner" {
		text, from = line(ctx)
	}
	switch d.Kind {
	case "edited":
		// Who edited it stays out: an account's name may be the one it signs in with.
		name = "edited.html"
		values["time"] = time.Now().In(zone).Format(timeLayout)
		values["previous"] = escapeText(e.Previous.Body)
		values["current"] = escapeText(c.Body)
		values["yiyanBody"] = html.EscapeString(text)
		values["yiyanFrom"] = html.EscapeString(from)
	case "guest":
		name = "guest.html"
		values["originAuthor"] = html.EscapeString(e.Parent.Author)
		values["repyComment"] = escapeText(c.Body)
		values["myComment"] = escapeText(e.Parent.Body)
		values["yiyanBody"] = html.EscapeString(text)
		values["yiyanFrom"] = html.EscapeString(from)
	default:
		status := w.statuses[c.Status]
		if status == "" {
			status = c.Status
		}
		values["ip"] = html.EscapeString(c.IP)
		values["manage"] = escapeURL(e.Site.AdminCommentsURL)
		values["comment"] = escapeText(c.Body)
		values["status"] = status
	}
	template, err := templates.ReadFile("templates/" + tag + "/" + name)
	if err != nil {
		return "", "", err
	}
	title := strings.Join(strings.Fields(fill(subject(s, d.Kind, tag), map[string]string{
		"site": e.Site.Title, "title": e.Target.Title, "action": w.actions[d.Kind],
	})), " ")
	return title, fill(string(template), values), nil
}

// send gives one email to MailGun. A refusal a retry cannot fix fails the event for good.
func send(ctx context.Context, s *settings, e *event, d delivery) error {
	subject, body, err := message(ctx, s, e, d)
	if err != nil {
		return err
	}
	sender := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", "").Replace(s.SenderName)
	form := url.Values{
		"from":    {fmt.Sprintf(`"%s" <%s>`, sender, s.FromAddress)},
		"to":      {d.To},
		"subject": {subject},
		"html":    {body},
	}
	status, text, err := post(ctx, s, form)
	switch {
	case err != nil:
		return err
	case status >= 200 && status < 300:
		return nil
	case refused(status):
		return sdk.Fail(fmt.Sprintf("MailGun 拒绝发送（HTTP %d）：%s", status, text))
	default:
		return fmt.Errorf("MailGun HTTP %d：%s", status, text)
	}
}

// unreachable is a request that never reached MailGun; a test in the admin console names it
// in the console's language.
type unreachable struct{ err error }

func (u *unreachable) Error() string { return "无法连接 MailGun：" + u.err.Error() }
func (u *unreachable) Unwrap() error { return u.err }

// refused is an answer a retry cannot change: a wrong key, domain or region, or a bad message.
func refused(status int) bool {
	return status == 400 || status == 401 || status == 403 || status == 404
}

// post gives a message to MailGun's messages API. It returns the status and MailGun's message,
// cut to 120 characters.
func post(ctx context.Context, s *settings, form url.Values) (int, string, error) {
	region := 0
	if s.Region >= 0 && s.Region < len(api) {
		region = s.Region
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost,
		api[region]+"/"+url.PathEscape(s.Domain)+"/messages", strings.NewReader(form.Encode()))
	req.SetBasicAuth("api", s.Key)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "iEcho Comment2MailGun")
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", &unreachable{err}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 65536))
	var answer struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &answer) != nil {
		// A body that is not JSON, such as a bare "Forbidden".
		answer.Message = strings.TrimSpace(string(raw))
	}
	text := []rune(answer.Message)
	if len(text) > 120 {
		text = text[:120]
	}
	return resp.StatusCode, string(text), nil
}
