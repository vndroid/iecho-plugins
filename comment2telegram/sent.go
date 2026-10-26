package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// The comments sent in the last seven days, in the plugin's data directory, so a retried event does
// not send its comment twice.
const keep = 7 * 24 * time.Hour

var errNoDir = errors.New("no data directory")

type entry struct {
	Key string `json:"key"`
	At  int64  `json:"at"`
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

// add records a sent comment, dropping those older than a day, and saves the log.
func (l *sentLog) add(key string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	kept := l.entries[:0]
	for _, old := range l.entries {
		if old.At >= now.Add(-keep).Unix() {
			kept = append(kept, old)
		}
	}
	l.entries = append(kept, entry{Key: key, At: now.Unix()})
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
