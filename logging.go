package hassioneer

import (
	"os"

	"log/slog"
)

type LogOptions struct {
	LogLevel *slog.Level `json:"loglevel,omitempty"`
}

// ConfigureSlog configures the default `slog` logger based on `opts`.
func ConfigureSlog(opts LogOptions) {
	logOptions := slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key != slog.TimeKey {
				return a
			}
			t := a.Value.Time()
			a.Value = slog.StringValue(t.Format("2006-01-02T15:04:05.999999Z07:00"))
			return a
		},
	}
	if opts.LogLevel == nil {
		logOptions.Level = slog.LevelDebug
	} else {
		logOptions.Level = opts.LogLevel
	}
	logHandler := slog.NewTextHandler(
		os.Stderr, &logOptions,
	)
	slog.SetDefault(slog.New(logHandler))
}
