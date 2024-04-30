package lights_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/mhagger/hassioneer/lights"
)

func TestDuration(t *testing.T) {
	var ld lights.Duration
	err := json.Unmarshal([]byte(`"10s"`), &ld)
	if err != nil {
		t.Fatal(err)
	}
	if ld.Duration != 10*time.Second {
		t.Errorf("%s should be %s", ld.Duration, 10*time.Second)
	}
}
