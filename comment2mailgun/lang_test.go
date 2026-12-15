package main

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

func languageEvent(t *testing.T, commentLanguage string, parentLanguage *string, edited bool) *event {
	t.Helper()
	// No sentence from the network: a refused connection leaves it empty at once.
	old := hitokoto
	hitokoto = "http://127.0.0.1:1/"
	t.Cleanup(func() { hitokoto = old })
	raw := map[string]any{
		"site":   map[string]any{"title": "Test Site", "timezone": "Asia/Hong_Kong", "url": "https://blog.example.com/", "admin_comments_url": "https://blog.example.com/admin/"},
		"target": map[string]any{"title": "Hello", "author_mail": "author@example.com"},
		"comment": map[string]any{"id": 2, "kind": "comment", "status": "approved", "author": "Ann", "mail": "ann@example.com",
			"body": "Hi", "created_at": 1700000000, "permalink": "https://blog.example.com/1#comment-2", "language": commentLanguage},
	}
	if parentLanguage != nil {
		raw["parent"] = map[string]any{"id": 1, "status": "approved", "author": "Bo", "mail": "bo@example.com", "body": "Yo", "language": *parentLanguage}
	}
	if edited {
		raw["previous"] = map[string]any{"body": "Old"}
	}
	payload, _ := json.Marshal(raw)
	var e event
	if err := json.Unmarshal(payload, &e); err != nil {
		t.Fatal(err)
	}
	return &e
}

func TestEveryLanguageHasEveryTemplateFilled(t *testing.T) {
	unfilled := regexp.MustCompile(`\{\w+\}`)
	for index, tag := range languages {
		s := &settings{Language: index}
		for _, kind := range []string{"owner", "guest", "edited"} {
			subject, body, err := message(context.Background(), s, languageEvent(t, tag, &tag, kind == "edited"), delivery{Kind: kind})
			if err != nil {
				t.Fatalf("%s %s: %v", tag, kind, err)
			}
			if found := unfilled.FindString(subject + body); found != "" {
				t.Fatalf("%s %s keeps %s", tag, kind, found)
			}
			if !strings.Contains(body, `lang="`+tag+`"`) || !strings.Contains(body, "data:image/png;base64,") {
				t.Fatalf("%s %s: no lang or banner", tag, kind)
			}
		}
	}
}

func TestEmailsFollowTheRecipientsBrowserLanguage(t *testing.T) {
	tw, unknown := "zh-TW", "fr"
	s := &settings{Language: 2} // Hong Kong for the owner; an unknown visitor gets zh-SG
	cases := []struct {
		kind, comment string
		parent        *string
		subject, says string
	}{
		{"guest", "", &tw, "[Test Site]:您在《Hello》的留言被回覆", "回覆時間："},
		{"guest", "", &unknown, "[Test Site]:您在《Hello》的评论被回复", `lang="zh-SG"`},
		{"edited", "zh-HK", nil, "[Test Site]:您在《Hello》的評論被修改", "修改後："},
		{"edited", "", nil, "[Test Site]:您在《Hello》的评论被修改", `lang="zh-SG"`},
		{"edited", "en", nil, "[Test Site]:您在《Hello》的评论被修改", `lang="zh-SG"`}, // no English yet
		{"owner", "zh-TW", nil, "[Test Site]:《Hello》有新的評論", "狀態：已通過"},
	}
	for _, c := range cases {
		subject, body, err := message(context.Background(), s, languageEvent(t, c.comment, c.parent, c.kind == "edited"), delivery{Kind: c.kind})
		if err != nil {
			t.Fatal(err)
		}
		if subject != c.subject || !strings.Contains(body, c.says) {
			t.Fatalf("%s %q: subject %q, says %q: %v", c.kind, c.comment, subject, c.says, strings.Contains(body, c.says))
		}
	}
}

func TestASitesOwnSubjectIsKeptInEveryLanguage(t *testing.T) {
	tw := "zh-TW"
	e := languageEvent(t, "", &tw, false)
	s := &settings{TitleGuest: "{site}: {action}!"}
	if subject, _, _ := message(context.Background(), s, e, delivery{Kind: "guest"}); subject != "Test Site: 回覆!" {
		t.Fatalf("own subject %q", subject)
	}
	// A cleared setting, spaces included, means the default.
	for _, cleared := range []string{"", "  \n "} {
		raw, _ := json.Marshal(map[string]string{"title_owner": cleared, "title_guest": cleared})
		got, err := read(raw)
		if err != nil {
			t.Fatal(err)
		}
		if subject, _, _ := message(context.Background(), got, e, delivery{Kind: "guest"}); subject != "[Test Site]:您在《Hello》的留言被回覆" {
			t.Fatalf("cleared guest %q: %q", cleared, subject)
		}
		if subject, _, _ := message(context.Background(), got, e, delivery{Kind: "owner"}); subject != "[Test Site]:《Hello》有新的评论" {
			t.Fatalf("cleared owner %q: %q", cleared, subject)
		}
	}
	// The default before {action} existed is a default too, not the site's own text.
	s.TitleGuest = "[{site}]:您在《{title}》的评论有了回复"
	if subject, _, _ := message(context.Background(), s, e, delivery{Kind: "guest"}); subject != "[Test Site]:您在《Hello》的留言被回覆" {
		t.Fatalf("old default %q", subject)
	}
}
