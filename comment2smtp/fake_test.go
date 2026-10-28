package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/textproto"
	"strings"
	"sync"
	"testing"
	"time"
)

type smtpOptions struct {
	implicit   bool
	noSTARTTLS bool
	mechanisms string
	authCode   int
	noGreeting bool
	dropQUIT   bool
}
type envelope struct{ from, to, raw string }
type fakeSMTP struct {
	mu       sync.Mutex
	listener net.Listener
	active   map[net.Conn]bool
	wg       sync.WaitGroup
	tls      *tls.Config
	roots    *x509.CertPool
	options  smtpOptions
	sent     []envelope
	auth     []string
	commands []string
	reject   map[string]int
	dataCode int
}

func fakeServer(t *testing.T, options smtpOptions) *fakeSMTP {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	certificate := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "smtp.example.test"}, DNSNames: []string{"smtp.example.test"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, certificate, certificate, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pair, err := tls.X509KeyPair(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: pk}))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSMTP{listener: listener, active: map[net.Conn]bool{}, tls: &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}, roots: roots, options: options, reject: map[string]int{}}
	oldDial, oldTLS := dialSMTP, smtpTLS
	dialSMTP = func(ctx context.Context, network, address string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, listener.Addr().String())
	}
	smtpTLS = func(host string) *tls.Config {
		return &tls.Config{ServerName: host, RootCAs: roots, MinVersion: tls.VersionTLS12}
	}
	f.wg.Add(1)
	go func() {
		defer f.wg.Done()
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			f.mu.Lock()
			f.active[conn] = true
			f.mu.Unlock()
			f.wg.Add(1)
			go f.serve(conn)
		}
	}()
	t.Cleanup(func() {
		listener.Close()
		f.mu.Lock()
		for conn := range f.active {
			conn.Close()
		}
		f.mu.Unlock()
		f.wg.Wait()
		dialSMTP, smtpTLS = oldDial, oldTLS
	})
	return f
}
func (f *fakeSMTP) snapshot() ([]envelope, []string, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]envelope(nil), f.sent...), append([]string(nil), f.auth...), append([]string(nil), f.commands...)
}
func (f *fakeSMTP) refuse(to string, code int) { f.mu.Lock(); defer f.mu.Unlock(); f.reject[to] = code }
func (f *fakeSMTP) serve(raw net.Conn) {
	defer f.wg.Done()
	defer raw.Close()
	defer func() { f.mu.Lock(); delete(f.active, raw); f.mu.Unlock() }()
	raw.SetDeadline(time.Now().Add(10 * time.Second))
	if f.options.noGreeting {
		var b [1]byte
		raw.Read(b[:])
		return
	}
	conn := raw
	encrypted := false
	if f.options.implicit {
		secure := tls.Server(raw, f.tls)
		if secure.Handshake() != nil {
			return
		}
		conn = secure
		encrypted = true
	}
	wire := textproto.NewConn(conn)
	reply := func(code int, text string) { _ = wire.PrintfLine("%d %s", code, text) }
	reply(220, "smtp.example.test ESMTP")
	from, to := "", ""
	for {
		line, err := wire.ReadLine()
		if err != nil {
			return
		}
		verb, arg, _ := strings.Cut(line, " ")
		verb = strings.ToUpper(verb)
		f.mu.Lock()
		f.commands = append(f.commands, verb)
		f.mu.Unlock()
		switch verb {
		case "EHLO":
			wire.PrintfLine("250-smtp.example.test")
			if !encrypted && !f.options.noSTARTTLS {
				wire.PrintfLine("250-STARTTLS")
			}
			if encrypted {
				methods := f.options.mechanisms
				if methods == "" {
					methods = "PLAIN LOGIN"
				}
				wire.PrintfLine("250-AUTH %s", methods)
			}
			reply(250, "8BITMIME")
		case "HELO":
			reply(250, "smtp.example.test")
		case "STARTTLS":
			reply(220, "Go ahead")
			secure := tls.Server(raw, f.tls)
			if secure.Handshake() != nil {
				return
			}
			conn = secure
			encrypted = true
			wire = textproto.NewConn(conn)
		case "AUTH":
			if !encrypted {
				reply(530, "TLS required")
				continue
			}
			mechanism, token, _ := strings.Cut(arg, " ")
			var user, password string
			switch mechanism {
			case "PLAIN":
				data, _ := base64.StdEncoding.DecodeString(token)
				parts := strings.Split(string(data), "\x00")
				if len(parts) == 3 {
					user, password = parts[1], parts[2]
				}
			case "LOGIN":
				reply(334, base64.StdEncoding.EncodeToString([]byte("Username:")))
				v, err := wire.ReadLine()
				if err != nil {
					return
				}
				u, _ := base64.StdEncoding.DecodeString(v)
				user = string(u)
				reply(334, base64.StdEncoding.EncodeToString([]byte("Password:")))
				v, err = wire.ReadLine()
				if err != nil {
					return
				}
				p, _ := base64.StdEncoding.DecodeString(v)
				password = string(p)
			default:
				reply(504, "Unsupported")
				continue
			}
			f.mu.Lock()
			f.auth = append(f.auth, mechanism+":"+user+":"+password)
			f.mu.Unlock()
			if f.options.authCode != 0 {
				reply(f.options.authCode, "credential-echo "+user+" "+password)
				continue
			}
			reply(235, "Authenticated")
		case "MAIL":
			from = strings.Trim(strings.Fields(strings.TrimPrefix(arg, "FROM:"))[0], "<>")
			reply(250, "Sender OK")
		case "RCPT":
			to = strings.Trim(strings.TrimPrefix(arg, "TO:"), "<>")
			f.mu.Lock()
			code := f.reject[to]
			f.mu.Unlock()
			if code != 0 {
				reply(code, "refused")
			} else {
				reply(250, "Recipient OK")
			}
		case "DATA":
			reply(354, "Send message")
			body, err := wire.ReadDotBytes()
			if err != nil {
				return
			}
			f.mu.Lock()
			code := f.dataCode
			if code == 0 {
				f.sent = append(f.sent, envelope{from, to, string(body)})
			}
			f.mu.Unlock()
			if code != 0 {
				reply(code, "not accepted")
			} else {
				reply(250, "Queued")
			}
		case "NOOP":
			reply(250, "OK")
		case "QUIT":
			if !f.options.dropQUIT {
				reply(221, "Bye")
			}
			return
		case "*":
			reply(501, "Cancelled")
		default:
			reply(500, fmt.Sprintf("Unknown %s", verb))
		}
	}
}
