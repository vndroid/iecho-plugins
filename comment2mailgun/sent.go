package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// The emails MailGun accepted in the last seven days, in the plugin's data directory: the limits count
// them, and a retried event skips the ones already sent. The feature counted its task records.
const keep = 7 * 24 * time.Hour

var errNoDir = errors.New("no data directory")

type entry struct {
	Key    string `json:"key"`
	Reply  string `json:"reply,omitempty"` // site, comment and address of a reply email
	Kind   string `json:"kind"`
	To     string `json:"to"`
	Source string `json:"source,omitempty"`
	At     int64  `json:"at"`
}

type sentLog struct {
	mu      sync.Mutex
	path    string
	entries []entry
	now     func() time.Time
}

var log = &sentLog{now: time.Now}

// open reads what an earlier run recorded; without a directory the log lives in memory only.
func (l *sentLog) open(dir string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if dir == "" {
		return errNoDir
	}
	l.path = filepath.Join(dir, "sent.json")
	raw, err := os.ReadFile(l.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, &l.entries)
}

func (l *sentLog) has(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, e := range l.entries {
		if e.Key == key {
			return true
		}
	}
	return false
}

// answered says whether the reply email of this comment to this address already went.
func (l *sentLog) answered(reply string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, e := range l.entries {
		if reply != "" && e.Reply == reply {
			return true
		}
	}
	return false
}

// limited says why this email may not go now, or "".
func (l *sentLog) limited(s *settings, d delivery) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now().Unix()
	hour, guests, interval := 0, 0, false
	for _, e := range l.entries {
		if e.At >= now-3600 {
			hour++
			if e.Kind == "guest" && d.Kind == "guest" && e.Source == d.Source {
				guests++
			}
		}
		// Reply and edit notices each keep their own interval, so an edit does not hold a reply back.
		if d.Kind != "owner" && e.Kind == d.Kind && s.GuestInterval > 0 &&
			e.At >= now-int64(s.GuestInterval) && sameMail(e.To, d.To) {
			interval = true
		}
	}
	switch {
	case s.SiteHourly > 0 && hour >= s.SiteHourly:
		return "全站每小时发信额度已用尽"
	case d.Kind == "owner":
		return ""
	case interval:
		return "同一邮箱通知间隔内已发送过"
	case d.Kind != "guest":
		return ""
	case s.SourceHourly > 0 && guests >= s.SourceHourly:
		return "该来源每小时访客通知额度已用尽"
	}
	return ""
}

// add records an email MailGun accepted, dropping those older than a day, and saves the log.
func (l *sentLog) add(e entry) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	e.At = now.Unix()
	kept := l.entries[:0]
	for _, old := range l.entries {
		if old.At >= now.Add(-keep).Unix() {
			kept = append(kept, old)
		}
	}
	l.entries = append(kept, e)
	if l.path == "" {
		return nil
	}
	raw, err := json.Marshal(l.entries)
	if err != nil {
		return err
	}
	temporary := l.path + ".tmp"
	if err := os.WriteFile(temporary, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, l.path)
}
