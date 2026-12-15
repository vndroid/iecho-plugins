package main

import (
	"context"
	"embed"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

//go:embed templates/*.html
var templates embed.FS

var (
	field    = regexp.MustCompile(`\{(\w+)\}`)
	statuses = map[string]string{"approved": "通过", "waiting": "待审", "spam": "垃圾"}
	// timeLayout is {time}: the site's local time with its UTC offset, such as 2026-12-15 21:32:53 (UTC+08:00).
	timeLayout = "2006-01-02 15:04:05 (UTC-07:00)"
	// actions is {action} in a subject: what happened, by the kind of email.
	actions = map[string]string{"owner": "新评论", "guest": "回复", "edited": "修改"}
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

// message is the subject and HTML body of one email.
func message(ctx context.Context, s *settings, e *event, d delivery) (string, string, error) {
	zone, err := time.LoadLocation(e.Site.Timezone)
	if err != nil {
		zone = time.UTC
	}
	c := e.Comment
	values := map[string]string{
		"site":        html.EscapeString(e.Site.Title),
		"siteUrl":     escapeURL(e.Site.URL),
		"title":       html.EscapeString(e.Target.Title),
		"author":      html.EscapeString(c.Author),
		"mail":        escapeMail(c.Mail),
		"permaLink":   escapeURL(c.Permalink),
		"currentYear": strconv.Itoa(time.Now().In(zone).Year()),
		"time":        time.Unix(c.CreatedAt, 0).In(zone).Format(timeLayout),
	}
	name, subject := "owner.html", s.TitleOwner
	switch d.Kind {
	case "edited":
		// Who edited it stays out: an account's name may be the one it signs in with.
		name, subject = "edited.html", s.TitleGuest
		values["time"] = time.Now().In(zone).Format(timeLayout)
		values["previous"] = escapeText(e.Previous.Body)
		values["current"] = escapeText(c.Body)
		values["yiyanBody"] = ""
		values["yiyanFrom"] = ""
	case "guest":
		name, subject = "guest.html", s.TitleGuest
		text, from := "", ""
		values["originAuthor"] = html.EscapeString(e.Parent.Author)
		values["repyComment"] = escapeText(c.Body)
		values["myComment"] = escapeText(e.Parent.Body)
		values["yiyanBody"] = html.EscapeString(text)
		values["yiyanFrom"] = html.EscapeString(from)
	default:
		status := statuses[c.Status]
		if status == "" {
			status = c.Status
		}
		values["ip"] = html.EscapeString(c.IP)
		values["manage"] = escapeURL(e.Site.AdminCommentsURL)
		values["comment"] = escapeText(c.Body)
		values["status"] = status
	}
	template, err := templates.ReadFile("templates/" + name)
	if err != nil {
		return "", "", err
	}
	subject = strings.Join(strings.Fields(fill(subject, map[string]string{
		"site": e.Site.Title, "title": e.Target.Title, "action": actions[d.Kind],
	})), " ")
	return subject, fill(string(template), values), nil
}
