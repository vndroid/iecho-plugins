package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// The longest comment text sent; a message holds at most 4096 characters.
const bodyLimit = 3000

var statusNames = map[string]string{"waiting": "待审核", "spam": "垃圾"}

// changeNames names both sides of a status change, approved included.
var changeNames = map[string]string{"approved": "已通过", "waiting": "待审核", "spam": "垃圾"}

func changeName(status string) string {
	if name := changeNames[status]; name != "" {
		return name
	}
	return status
}

// clipTo cuts text to limit characters.
func clipTo(text string, limit int) string {
	body := []rune(strings.TrimSpace(text))
	if len(body) > limit {
		body = append(body[:limit], '…')
	}
	return string(body)
}

// MarkdownV2 needs these characters escaped outside entities.
var markdown = strings.NewReplacer(
	`\`, `\\`, "_", `\_`, "*", `\*`, "[", `\[`, "]", `\]`, "(", `\(`, ")", `\)`, "~", `\~`,
	"`", "\\`", ">", `\>`, "#", `\#`, "+", `\+`, "-", `\-`, "=", `\=`, "|", `\|`, "{", `\{`,
	"}", `\}`, ".", `\.`, "!", `\!`,
)

// escape makes text plain inside a MarkdownV2 message.
func escape(text string) string { return markdown.Replace(text) }

// escapeURL is a link's (...) part, where only ")" and "\" are escaped.
func escapeURL(link string) string {
	return strings.NewReplacer(`\`, `\\`, ")", `\)`).Replace(link)
}

// message is the comment as MarkdownV2.
func message(e *event) string {
	c := e.Comment
	title := "新评论"
	if e.Parent != nil {
		title = "新回复"
	}
	if name := statusNames[c.Status]; name != "" {
		title += "（" + name + "）"
	}
	switch {
	case e.Previous != nil:
		title = "评论被修改"
		if name := statusNames[c.Status]; name != "" {
			title += "（" + name + "）"
		}
	case e.Before != "":
		title = "评论状态变化：" + changeName(e.Before) + " → " + changeName(c.Status)
	}
	heading := "*" + escape(title) + "*"
	if parts, err := url.Parse(c.Permalink); err == nil && (parts.Scheme == "https" || parts.Scheme == "http") {
		post := e.Target.Title
		if post == "" {
			post = c.Permalink
		}
		heading += " · [" + escape(post) + "](" + escapeURL(c.Permalink) + ")"
	}
	lines := []string{
		heading,
		"*Username:* " + escape(c.Author),
		"*E\\-mail:* " + escape(c.Mail),
	}
	if e.Parent != nil {
		lines = append(lines, "*Reply to:* "+escape(e.Parent.Author))
	}
	if e.Previous != nil {
		if e.Editor != nil && e.Editor.Name != "" {
			lines = append(lines, "*Edited by:* "+escape(e.Editor.Name))
		}
		// Two long texts must still fit the 4096 characters of one message.
		half := bodyLimit / 2
		lines = append(lines, "*Before:* "+escape(clipTo(e.Previous.Body, half)), "*After:* "+escape(clipTo(c.Body, half)))
		return strings.Join(lines, "\n")
	}
	lines = append(lines, "*Comment:* "+escape(clipTo(c.Body, bodyLimit)))
	return strings.Join(lines, "\n")
}

// refusal is an answer a retry cannot change: a wrong token or chat, a bot that was removed.
type refusal struct{ text string }

func (r *refusal) Error() string { return r.text }

func client(s *settings) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	if s.Proxy != "" {
		if proxy, err := url.Parse(s.Proxy); err == nil {
			transport.Proxy = http.ProxyURL(proxy)
		}
	}
	return &http.Client{Timeout: 20 * time.Second, Transport: transport}
}

// call posts a Bot API method and decodes its result into out (when not nil).
func call(ctx context.Context, s *settings, method string, body any, out any) error {
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		s.APIBase+"/bot"+s.BotToken+"/"+method, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client(s).Do(req)
	if err != nil {
		// The URL holds the token: keep it out of the message.
		return fmt.Errorf("无法连接 Telegram（%s）", strings.ReplaceAll(errText(err), s.BotToken, "…"))
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var answer struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		ErrorCode   int             `json:"error_code"`
		Description string          `json:"description"`
		Parameters  struct {
			RetryAfter      int   `json:"retry_after"`
			MigrateToChatID int64 `json:"migrate_to_chat_id"`
		} `json:"parameters"`
	}
	if json.Unmarshal(data, &answer) != nil {
		return fmt.Errorf("Telegram HTTP %d：%s", resp.StatusCode, firstLine(string(data)))
	}
	if answer.OK {
		if out != nil {
			return json.Unmarshal(answer.Result, out)
		}
		return nil
	}
	code := answer.ErrorCode
	if code == 0 {
		code = resp.StatusCode
	}
	text := fmt.Sprintf("Telegram 拒绝了请求（%d）：%s", code, answer.Description)
	switch {
	case answer.Parameters.MigrateToChatID != 0:
		return &refusal{fmt.Sprintf("群组已升级为超级群组，请把 Chat ID 改为 %d", answer.Parameters.MigrateToChatID)}
	case code == 429:
		return fmt.Errorf("Telegram 限流，%d 秒后可以重试", answer.Parameters.RetryAfter)
	case code == 400 || code == 401 || code == 403 || code == 404:
		return &refusal{text}
	}
	return fmt.Errorf("%s", text)
}

// getMe is the bot's username, which also proves the token works.
func getMe(ctx context.Context, s *settings) (string, error) {
	var bot struct {
		Username string `json:"username"`
	}
	if err := call(ctx, s, "getMe", map[string]any{}, &bot); err != nil {
		return "", err
	}
	return bot.Username, nil
}

func sendMessage(ctx context.Context, s *settings, text string, silent bool) error {
	body := map[string]any{
		"chat_id":              s.ChatID,
		"text":                 text,
		"parse_mode":           "MarkdownV2",
		"disable_notification": silent,
		"link_preview_options": map[string]bool{"is_disabled": true},
	}
	if s.ThreadID > 0 {
		body["message_thread_id"] = s.ThreadID
	}
	return call(ctx, s, "sendMessage", body, nil)
}

func errText(err error) string {
	var e *url.Error
	if errors.As(err, &e) {
		return e.Err.Error()
	}
	return err.Error()
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if runes := []rune(line); len(runes) > 120 {
		line = string(runes[:120])
	}
	return line
}
