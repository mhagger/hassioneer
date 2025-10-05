package options

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v2"
)

// ReadOwn reads self-managed options of the add-on from the
// `addon_config` in `/config`. The first argument is the filename
// relative to that path.
func ReadOwn(filename string, v any) error {
	path := filepath.Join("/config", filename)
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("opening config file '%s': %w", path, err)
	}
	defer f.Close()

	decoder := yaml.NewDecoder(f)
	if err := decoder.Decode(v); err != nil {
		return fmt.Errorf("parsing YAML options '%s': %w", path, err)
	}

	return nil
}
