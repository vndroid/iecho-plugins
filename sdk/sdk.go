// Package sdk serves the iEcho plugin protocol (docs/PLUGINS.md in the iEcho repository), so a plugin only supplies
// what to do with its settings and how to answer its hooks:
//
//	func main() {
//		sdk.Main(sdk.Plugin{
//			Configure: func(raw json.RawMessage) error { ... },
//			Hooks:     map[string]sdk.Hook{"admin_nav": nav},
//			Events:    map[string]sdk.Event{"comment_submitted": notify},
//		})
//	}
//
// The plugin host starts the program with IECHO_PLUGIN_SOCKET, the Unix socket to answer on,
// and IECHO_PLUGIN_DATA_DIR, the directory for its own files, and stops it with SIGTERM.
package sdk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"syscall"
	"time"
)

// APIVersion is the protocol version this package speaks.
const APIVersion = 1

// Hook answers one hook call. The payload is the JSON the backend sent; the result is
// encoded as JSON, nil as null. An error answers 500 with its text.
type Hook func(ctx context.Context, payload json.RawMessage) (any, error)

// Event handles one event the backend delivers from its task queue. Returning nil marks it
// done; Skip(reason) done without effect; Fail(reason) failed for good, for errors a retry
// cannot fix. Any other error is retried after 1, 5 and 30 minutes, then marked failed, so a
// handler that does several things should note what it finished and not do it again.
type Event func(ctx context.Context, payload json.RawMessage) error

// EventInfo identifies a delivery, unchanged on retries. Each plugin owns its receipts.
type EventInfo struct {
	ID         string
	Version    int
	OccurredAt int64
	SiteID     string
}

type eventContextKey struct{}

// EventMetadata returns the envelope forwarded by the host, without changing the JSON body.
func EventMetadata(ctx context.Context) (EventInfo, bool) {
	value, ok := ctx.Value(eventContextKey{}).(EventInfo)
	return value, ok
}

// DeliveryKey is scoped to a persistent site identity. Keep receipts in each plugin's data.
func DeliveryKey(ctx context.Context) (string, error) {
	info, ok := EventMetadata(ctx)
	if !ok {
		return "", errors.New("缺少事件元数据")
	}
	return info.SiteID + ":" + info.ID, nil
}

var siteIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func eventInfo(header http.Header) (EventInfo, bool, error) {
	info := EventInfo{ID: header.Get("X-IEcho-Event-Id"), SiteID: header.Get("X-IEcho-Site-Id")}
	version, timestamp := header.Get("X-IEcho-Event-Version"), header.Get("X-IEcho-Event-Time")
	if info.ID == "" && info.SiteID == "" && version == "" && timestamp == "" {
		return info, false, nil
	}
	id, idErr := strconv.ParseUint(info.ID, 10, 64)
	at, timeErr := strconv.ParseInt(timestamp, 10, 64)
	if idErr != nil || id == 0 || version != "1" || timeErr != nil || at < 0 || !siteIDPattern.MatchString(info.SiteID) {
		return info, false, errors.New("事件元数据无效或版本不支持")
	}
	info.Version, info.OccurredAt = 1, at
	return info, true, nil
}

type outcome struct {
	skip    bool
	message string
}

func (o outcome) Error() string { return o.message }

// Skip ends an event without effect, such as an email nobody is to receive.
func Skip(reason string) error { return outcome{skip: true, message: reason} }

// Fail ends an event as failed without retrying, such as one an API refused.
func Fail(reason string) error { return outcome{message: reason} }

// Plugin is what a plugin supplies.
type Plugin struct {
	// Configure receives the settings, a JSON object keyed as in plugin.toml, before the first
	// hook call and again whenever the administrator saves them. An error refuses them.
	Configure func(settings json.RawMessage) error
	// Hooks by name, the ones listed in plugin.toml.
	Hooks map[string]Hook
	// Events by name, the ones listed in plugin.toml.
	Events map[string]Event
}

// Handler is the protocol over HTTP, for tests and for Serve.
func Handler(p Plugin) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]int{"api": APIVersion})
	})
	mux.HandleFunc("PUT /config", func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil || !json.Valid(raw) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "设置不是有效的 JSON"})
			return
		}
		if p.Configure != nil {
			if err := p.Configure(raw); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /hooks/{name}", func(w http.ResponseWriter, r *http.Request) {
		hook := p.Hooks[r.PathValue("name")]
		if hook == nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "没有这个钩子"})
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64*1024))
		if err != nil || (len(raw) > 0 && !json.Valid(raw)) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求不是有效的 JSON"})
			return
		}
		if len(raw) == 0 {
			raw = []byte("{}")
		}
		result, err := hook(r.Context(), raw)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, result)
	})
	mux.HandleFunc("POST /events/{name}", func(w http.ResponseWriter, r *http.Request) {
		event := p.Events[r.PathValue("name")]
		if event == nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "没有这个事件"})
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil || !json.Valid(raw) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "事件不是有效的 JSON"})
			return
		}
		info, present, err := eventInfo(r.Header)
		if err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
			return
		}
		if present {
			r = r.WithContext(context.WithValue(r.Context(), eventContextKey{}, info))
		}
		var result outcome
		switch err := event(r.Context(), raw); {
		case err == nil:
			writeJSON(w, http.StatusOK, map[string]string{"status": "done"})
		case errors.As(err, &result) && result.skip:
			writeJSON(w, http.StatusOK, map[string]string{"status": "skipped", "message": result.message})
		case errors.As(err, &result):
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": result.message})
		default:
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		}
	})
	return mux
}

// Serve answers on the socket the host named until SIGTERM or SIGINT.
func Serve(p Plugin) error {
	socket := os.Getenv("IECHO_PLUGIN_SOCKET")
	if socket == "" {
		return errors.New("IECHO_PLUGIN_SOCKET is not set: plugins are started by the plugin host")
	}
	_ = os.Remove(socket)
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	if err := os.Chmod(socket, 0o600); err != nil {
		listener.Close()
		return err
	}
	server := &http.Server{Handler: Handler(p), ReadHeaderTimeout: 5 * time.Second}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-stop
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	}()
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Main runs Serve and exits with status 1 when it fails, logging why.
func Main(p Plugin) {
	if err := Serve(p); err != nil {
		Logger().Error("plugin stopped", "error", err)
		os.Exit(1)
	}
}

// DataDir is the plugin's own directory for files it keeps; it survives upgrades.
func DataDir() string { return os.Getenv("IECHO_PLUGIN_DATA_DIR") }

// Logger writes to stderr, which the host copies into its log under the plugin's id.
func Logger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	raw, err := json.Marshal(value)
	if err != nil {
		status, raw = http.StatusInternalServerError, []byte(fmt.Sprintf(`{"error":%q}`, err.Error()))
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}
