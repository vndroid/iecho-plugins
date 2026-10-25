// HelloWorld shows a word of the administrator's choosing in the admin top bar, like the
// HelloWorld plugin Typecho ships, which echoes its "说点什么" setting through the navBar hook.
// It is also the template for new plugins: plugin.toml, one program, the sdk package.
package main

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"

	"iecho.local/plugins/sdk"
)

type settings struct {
	Word string `json:"word"`
}

var current atomic.Pointer[settings]

func configure(raw json.RawMessage) error {
	var next settings
	if err := json.Unmarshal(raw, &next); err != nil {
		return err
	}
	current.Store(&next)
	return nil
}

// adminNav is the top-bar label; an emptied setting shows nothing.
func adminNav(ctx context.Context, payload json.RawMessage) (any, error) {
	now := current.Load()
	if now == nil || strings.TrimSpace(now.Word) == "" {
		return nil, nil
	}
	return map[string]string{"type": "success", "text": strings.TrimSpace(now.Word)}, nil
}

func plugin() sdk.Plugin {
	return sdk.Plugin{Configure: configure, Hooks: map[string]sdk.Hook{"admin_nav": adminNav}}
}

func main() {
	sdk.Main(plugin())
}
