package main

import (
	"log/slog"
	"os"
	"strings"

	plugins "github.com/goharbormaster/harbormaster/pkg/plugins"
	"github.com/hashicorp/go-plugin"
)

// pluginLoggerHandler renders JSON log lines in the hclog shape the
// go-plugin host expects (@message/@level keys, lowercase level).
// Lines carrying a "cluster" attribute are mirrored by the host into
// that cluster's Web UI job log.
func pluginLoggerHandler() slog.Handler {
	return slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelDebug,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			switch a.Key {
			case slog.MessageKey:
				a.Key = "@message"
			case slog.LevelKey:
				a.Key = "@level"
				a.Value = slog.StringValue(strings.ToLower(a.Value.String()))
			}
			return a
		},
	})
}

func main() {
	slog.SetDefault(slog.New(pluginLoggerHandler()))
	plugin.Serve(&plugin.ServeConfig{
		HandshakeConfig: plugins.Handshake,
		Plugins: map[string]plugin.Plugin{
			plugins.DrydockPluginName: &plugins.DrydockPlugin{Impl: &KubeVirtDrydock{}},
		},
	})
}

func (d *KubeVirtDrydock) GetConnectionSchema() ([]plugins.ConnFieldSchema, error) {
	return ConnectionSchema, nil
}

func (d *KubeVirtDrydock) GetAdditionalSchema() ([]plugins.AdditionalFieldSchema, error) {
	return AdditionalSchema, nil
}

func (d *KubeVirtDrydock) GetSettingsSchema() ([]plugins.SettingsFieldSchema, error) {
	return SettingsSchema, nil
}

func (d *KubeVirtDrydock) GetPerNodeSchema() ([]plugins.PerNodeFieldSchema, error) {
	return PerNodeSchema, nil
}
