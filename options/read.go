package options

import (
	"encoding/json"
	"os"
)

// Read reads the add-on's top-level options into `opts`. The
// top-level options are initialized from the `options` field of
// `config.yaml` and changeable via the add-on's "Configuration" tab.
// Home Assistant puts them in `/data/options.json` for us in JSON
// format.
func Read(opts any) error {
	f, err := os.Open("/data/options.json")
	if err != nil {
		return err
	}
	defer f.Close()

	decoder := json.NewDecoder(f)
	if err := decoder.Decode(opts); err != nil {
		return err
	}

	return nil
}
