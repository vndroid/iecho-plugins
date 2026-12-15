package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"iecho.local/plugins/sdk"
)

// These seams let the protocol tests use a local SMTP server and a private test CA.
// Production always verifies the configured hostname against the system trust store.
var dialSMTP = (&net.Dialer{Timeout: 10 * time.Second}).DialContext
var smtpTLS = func(host string) *tls.Config {
	return &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
}

const smtpTimeout = 15 * time.Second

// smtpError never includes a server's free-form response: AUTH replies may echo credentials.
func smtpError(stage string, err error) error {
	var reply *textproto.Error
	if errors.As(err, &reply) {
		message := fmt.Sprintf("SMTP %s失败（%d）", stage, reply.Code)
		if reply.Code >= 500 && reply.Code <= 599 {
			return sdk.Fail(message)
		}
		return errors.New(message)
	}
	var unknown x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var invalid x509.CertificateInvalidError
	if errors.As(err, &unknown) || errors.As(err, &hostname) || errors.As(err, &invalid) {
		return sdk.Fail("SMTP TLS 证书校验失败，请检查服务器名称及证书信任链")
	}
	return fmt.Errorf("SMTP %s失败，请检查服务器连接、TLS 设置或超时", stage)
}

// loginAuth supports servers advertising LOGIN without PLAIN. It is used only after TLS.
type loginAuth struct{ username, password string }

func (a loginAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if !server.TLS {
		return "", nil, errors.New("LOGIN requires TLS")
	}
	return "LOGIN", nil, nil
}

func (a loginAuth) Next(challenge []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch strings.ToLower(strings.TrimSpace(string(challenge))) {
	case "username:", "username":
		return []byte(a.username), nil
	case "password:", "password":
		return []byte(a.password), nil
	default:
		return nil, errors.New("unexpected LOGIN challenge")
	}
}

func connect(ctx context.Context, s *settings) (*smtp.Client, net.Conn, error) {
	conn, err := dialSMTP(ctx, "tcp", net.JoinHostPort(s.Host, strconv.Itoa(s.Port)))
	if err != nil {
		return nil, nil, smtpError("连接", err)
	}
	ok := false
	defer func() {
		if !ok {
			_ = conn.Close()
		}
	}()
	if deadline, present := ctx.Deadline(); present {
		if err := conn.SetDeadline(deadline); err != nil {
			return nil, nil, smtpError("设置超时", err)
		}
	}
	// NewClient and STARTTLS have no context argument; closing the socket interrupts them.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer func() {
		if !ok {
			stop()
		}
	}()
	transport := conn
	config := smtpTLS(s.Host)
	if s.Security == 1 {
		secure := tls.Client(conn, config)
		if err := secure.HandshakeContext(ctx); err != nil {
			return nil, nil, smtpError("TLS 握手", err)
		}
		transport = secure
	}
	client, err := smtp.NewClient(transport, s.Host)
	if err != nil {
		return nil, nil, smtpError("读取欢迎信息", err)
	}
	if s.Security == 0 {
		if supports, _ := client.Extension("STARTTLS"); !supports {
			return nil, nil, sdk.Fail("SMTP 服务器未提供 STARTTLS，已拒绝明文发送")
		}
		if err := client.StartTLS(config); err != nil {
			return nil, nil, smtpError("STARTTLS", err)
		}
	}
	state, secure := client.TLSConnectionState()
	if !secure || !state.HandshakeComplete {
		return nil, nil, sdk.Fail("SMTP 未建立 TLS，已拒绝发送")
	}
	if s.Authenticate {
		_, advertised := client.Extension("AUTH")
		var auth smtp.Auth
		for _, method := range strings.Fields(strings.ToUpper(advertised)) {
			if method == "PLAIN" {
				auth = smtp.PlainAuth("", s.Username, s.Password, s.Host)
				break
			}
			if method == "LOGIN" {
				auth = loginAuth{s.Username, s.Password}
			}
		}
		if auth == nil {
			return nil, nil, sdk.Fail("SMTP 服务器未提供 PLAIN 或 LOGIN 认证")
		}
		if err := client.Auth(auth); err != nil {
			return nil, nil, smtpError("认证", err)
		}
	}
	// Keep cancellation attached until the operation closes its socket. Stop it on Close.
	ok = true
	return client, &cancelConn{Conn: conn, stop: stop}, nil
}

type cancelConn struct {
	net.Conn
	stop func() bool
}

func (c *cancelConn) Close() error {
	c.stop()
	return c.Conn.Close()
}

func probe(ctx context.Context, s *settings) error {
	ctx, cancel := context.WithTimeout(ctx, smtpTimeout)
	defer cancel()
	client, conn, err := connect(ctx, s)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := client.Noop(); err != nil {
		return smtpError("检查连接", err)
	}
	finish(client, conn)
	return nil
}

func finish(client *smtp.Client, conn net.Conn) {
	// A lost QUIT acknowledgement must not turn an accepted DATA into a retry.
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	_ = client.Quit()
}

func send(ctx context.Context, s *settings, e *event, d delivery) error {
	identity, err := sdk.DeliveryKey(ctx)
	if err != nil {
		return sdk.Fail(err.Error())
	}
	message, err := wireMessage(ctx, s, e, d, identity)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, smtpTimeout)
	defer cancel()
	client, conn, err := connect(ctx, s)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := client.Mail(s.FromAddress); err != nil {
		return smtpError("设置发件人", err)
	}
	if err := client.Rcpt(d.To); err != nil {
		return smtpError("设置收件人", err)
	}
	data, err := client.Data()
	if err != nil {
		return smtpError("开始发送", err)
	}
	if _, err := data.Write(message); err != nil {
		return smtpError("传输邮件", err)
	}
	if err := data.Close(); err != nil {
		return smtpError("确认投递", err)
	}
	finish(client, conn)
	return nil
}

func wireMessage(ctx context.Context, s *settings, e *event, d delivery, identity string) ([]byte, error) {
	subject, body, err := message(ctx, s, e, d)
	if err != nil {
		return nil, err
	}
	var random [16]byte
	if _, err := io.ReadFull(rand.Reader, random[:]); err != nil {
		return nil, errors.New("无法生成邮件标识")
	}
	boundary := "iecho-" + hex.EncodeToString(random[:])
	key := sha256.Sum256([]byte(identity + ":" + d.Kind + ":" + strings.ToLower(d.To)))
	var out bytes.Buffer
	fmt.Fprintf(&out, "From: %s\r\n", (&mail.Address{Name: s.SenderName, Address: s.FromAddress}).String())
	fmt.Fprintf(&out, "To: %s\r\n", (&mail.Address{Address: d.To}).String())
	encodedSubject := mime.BEncoding.Encode("UTF-8", subject)
	encodedSubject = strings.ReplaceAll(encodedSubject, "?= =?", "?=\r\n =?")
	fmt.Fprintf(&out, "Subject: %s\r\n", encodedSubject)
	fmt.Fprintf(&out, "Date: %s\r\n", time.Now().UTC().Format(time.RFC1123Z))
	fmt.Fprintf(&out, "Message-ID: <%x@%s>\r\n", key, s.FromAddress[strings.LastIndexByte(s.FromAddress, '@')+1:])
	fmt.Fprintf(&out, "MIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=%q\r\n\r\n", boundary)
	text := fmt.Sprintf("%s\n%s\n%s: %s\n%s\n", e.Site.Title, e.Target.Title, e.Comment.Author, e.Comment.Body, e.Comment.Permalink)
	if d.Kind == "edited" {
		w := vocabulary[emailLanguage(s, e, d)]
		text = fmt.Sprintf("%s\n%s\n%s%s\n%s%s\n%s\n", e.Site.Title, e.Target.Title, w.before, e.Previous.Body, w.after, e.Comment.Body, e.Comment.Permalink)
	}
	for _, part := range []struct{ kind, body string }{{"plain", text}, {"html", body}} {
		fmt.Fprintf(&out, "--%s\r\nContent-Type: text/%s; charset=UTF-8\r\nContent-Transfer-Encoding: base64\r\n\r\n", boundary, part.kind)
		encoded := base64.StdEncoding.EncodeToString([]byte(part.body))
		for len(encoded) > 76 {
			fmt.Fprintf(&out, "%s\r\n", encoded[:76])
			encoded = encoded[76:]
		}
		fmt.Fprintf(&out, "%s\r\n", encoded)
	}
	fmt.Fprintf(&out, "--%s--\r\n", boundary)
	return out.Bytes(), nil
}
