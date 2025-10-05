package options

import (
	"encoding/json"
	"log/slog"
	"os"
)

type LogOptions struct {
	LogLevel *slog.Level `json:"loglevel,omitempty"`
}

type Options struct {
	LogOptions
}

// Read reads the add-on's top-level options, which are initialized
// from the `options` field of `config.yaml` and changeable via the
// add-on's "Configuration" tab. Home Assistant puts them in
// `/data/options.json` for us in JSON format.
func Read() (Options, error) {
	f, err := os.Open("/data/options.json")
	if err != nil {
		return Options{}, err
	}
	defer f.Close()

	decoder := json.NewDecoder(f)
	var options Options
	if err := decoder.Decode(&options); err != nil {
		return Options{}, err
	}

	return options, nil
}
