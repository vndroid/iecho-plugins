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

//go:embed templates
var templates embed.FS

var (
	field = regexp.MustCompile(`\{(\w+)\}`)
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
	switch d.Kind {
	case "edited":
		// Who edited it stays out: an account's name may be the one it signs in with.
		name = "edited.html"
		values["time"] = time.Now().In(zone).Format(timeLayout)
		values["previous"] = escapeText(e.Previous.Body)
		values["current"] = escapeText(c.Body)
		values["yiyanBody"] = ""
		values["yiyanFrom"] = ""
	case "guest":
		name = "guest.html"
		text, from := "", ""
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
