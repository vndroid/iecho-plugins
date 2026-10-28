package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSTARTTLSAndImplicitTLSSupportPLAINAndLOGIN(t *testing.T) {
	for _, implicit := range []bool{false, true} {
		for _, mechanism := range []string{"PLAIN", "LOGIN"} {
			name := mechanism
			if implicit {
				name += "/implicit"
			} else {
				name += "/starttls"
			}
			t.Run(name, func(t *testing.T) {
				f := fakeServer(t, smtpOptions{implicit: implicit, mechanisms: mechanism})
				security := 0
				if implicit {
					security = 1
				}
				h := configureHandler(t, map[string]any{"security": security})
				if code, body := do(h, "POST", "/events/comment_submitted", submitted(1, "approved", "a@example.com", "x", nil, nil)); code != 200 {
					t.Fatalf("%d %s", code, body)
				}
				sent, auth, commands := f.snapshot()
				if len(sent) != 1 || len(auth) != 1 || auth[0] != mechanism+":sender@example.com: secret " {
					t.Fatalf("send/auth %+v %v", sent, auth)
				}
				hasTLS := false
				for _, c := range commands {
					if c == "STARTTLS" {
						hasTLS = true
					}
				}
				if hasTLS == implicit {
					t.Fatal("wrong transport mode")
				}
			})
		}
	}
}

func TestProbeUsesUnsavedValuesWithoutSendingOrChangingConfiguration(t *testing.T) {
	f := fakeServer(t, smtpOptions{})
	h := configureHandler(t, nil)
	v := values()
	v["password"] = "different password"
	raw, _ := json.Marshal(map[string]any{"settings": v})
	if code, body := do(h, "POST", "/hooks/test_settings", string(raw)); code != 200 || !strings.Contains(body, `"type":"success"`) || !strings.Contains(body, "未发送邮件") {
		t.Fatalf("%d %s", code, body)
	}
	sent, auth, commands := f.snapshot()
	if len(sent) != 0 || len(auth) != 1 || auth[0] != "PLAIN:sender@example.com:different password" {
		t.Fatalf("probe: %+v %+v", sent, auth)
	}
	for _, c := range commands {
		if c == "MAIL" || c == "RCPT" || c == "DATA" {
			t.Fatal("probe sent mail")
		}
	}
	if current.Load().Password != " secret " {
		t.Fatal("probe saved the form")
	}
}

func TestRefusesTLSStrippingUntrustedCertificatesAndWrongHostnames(t *testing.T) {
	for _, mode := range []string{"missing STARTTLS", "unknown CA", "wrong hostname"} {
		t.Run(mode, func(t *testing.T) {
			f := fakeServer(t, smtpOptions{noSTARTTLS: mode == "missing STARTTLS"})
			h := configureHandler(t, nil)
			switch mode {
			case "unknown CA":
				smtpTLS = func(host string) *tls.Config { return &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12} }
			case "wrong hostname":
				smtpTLS = func(host string) *tls.Config {
					return &tls.Config{ServerName: "other.example.test", RootCAs: f.roots, MinVersion: tls.VersionTLS12}
				}
			}
			code, body := do(h, "POST", "/events/comment_submitted", submitted(1, "approved", "a@example.com", "x", nil, nil))
			if code != 422 {
				t.Fatalf("%d %s", code, body)
			}
			sent, auth, commands := f.snapshot()
			if len(sent) != 0 || len(auth) != 0 {
				t.Fatal("credentials or mail sent before trusted TLS")
			}
			for _, c := range commands {
				if c == "MAIL" {
					t.Fatal("MAIL before TLS")
				}
			}
		})
	}
}

func TestAuthenticationRejectionsAreRedactedAndClassified(t *testing.T) {
	for _, code := range []int{454, 535} {
		t.Run(strconv.Itoa(code), func(t *testing.T) {
			f := fakeServer(t, smtpOptions{authCode: code})
			h := configureHandler(t, nil)
			status, body := do(h, "POST", "/events/comment_submitted", submitted(1, "approved", "a@example.com", "x", nil, nil))
			want := 503
			if code >= 500 {
				want = 422
			}
			if status != want || strings.Contains(body, "secret") || strings.Contains(body, "sender@example.com") || strings.Contains(body, "credential-echo") {
				t.Fatalf("%d %s", status, body)
			}
			sent, _, _ := f.snapshot()
			if len(sent) != 0 || len(log.entries) != 0 {
				t.Fatal("failed authentication counted as delivery")
			}
		})
	}
}

func TestUnsupportedAuthenticationAndOptionalUnauthenticatedTLS(t *testing.T) {
	t.Run("unsupported", func(t *testing.T) {
		f := fakeServer(t, smtpOptions{mechanisms: "XOAUTH2"})
		h := configureHandler(t, nil)
		if code, body := do(h, "POST", "/events/comment_submitted", submitted(1, "approved", "a@example.com", "x", nil, nil)); code != 422 || !strings.Contains(body, "PLAIN 或 LOGIN") {
			t.Fatalf("%d %s", code, body)
		}
		sent, auth, _ := f.snapshot()
		if len(sent)+len(auth) != 0 {
			t.Fatal("unexpected send/auth")
		}
	})
	t.Run("no auth", func(t *testing.T) {
		f := fakeServer(t, smtpOptions{})
		h := configureHandler(t, map[string]any{"authenticate": false})
		if code, body := do(h, "POST", "/events/comment_submitted", submitted(1, "approved", "a@example.com", "x", nil, nil)); code != 200 {
			t.Fatalf("%d %s", code, body)
		}
		sent, auth, _ := f.snapshot()
		if len(sent) != 1 || len(auth) != 0 {
			t.Fatal("unexpected send/auth")
		}
	})
}

func TestDataRejectionDoesNotCreateReceiptAndQUITLossDoesNotResend(t *testing.T) {
	t.Run("DATA reply", func(t *testing.T) {
		f := fakeServer(t, smtpOptions{})
		h := configureHandler(t, nil)
		for _, code := range []int{450, 550, 0} {
			f.mu.Lock()
			f.dataCode = code
			f.mu.Unlock()
			status, body := do(h, "POST", "/events/comment_submitted", submitted(1, "approved", "a@example.com", "x", nil, nil))
			want := 200
			if code == 450 {
				want = 503
			}
			if code == 550 {
				want = 422
			}
			if status != want {
				t.Fatalf("%d %s", status, body)
			}
			if code != 0 && len(log.entries) != 0 {
				t.Fatal("rejected DATA recorded")
			}
		}
		sent, _, _ := f.snapshot()
		if len(sent) != 1 || len(log.entries) != 1 {
			t.Fatal("delivery not recorded after DATA 250")
		}
	})
	t.Run("QUIT reply lost", func(t *testing.T) {
		f := fakeServer(t, smtpOptions{dropQUIT: true})
		h := configureHandler(t, nil)
		for range 2 {
			if code, body := do(h, "POST", "/events/comment_submitted", submitted(1, "approved", "a@example.com", "x", nil, nil)); code != 200 {
				t.Fatalf("%d %s", code, body)
			}
		}
		sent, _, _ := f.snapshot()
		if len(sent) != 1 {
			t.Fatal("QUIT error resent accepted mail")
		}
	})
}

func TestCancellationInterruptsSMTPGreeting(t *testing.T) {
	_ = fakeServer(t, smtpOptions{noGreeting: true})
	_ = configureHandler(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := probe(ctx, current.Load()); err == nil {
		t.Fatal("hung greeting succeeded")
	}
	if time.Since(start) > time.Second {
		t.Fatal("cancellation did not close SMTP socket")
	}
}
