package lights_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/mhagger/hassioneer/lights"
)

func TestDuration(t *testing.T) {
	var ld lights.Duration
	err := json.Unmarshal([]byte(`{"hours":2,"minutes":3,"seconds":4}`), &ld)
	if err != nil {
		t.Fatal(err)
	}
	expected := 2*time.Hour + 3*time.Minute + 4*time.Second
	if ld.ToDuration() != expected {
		t.Errorf("%v should be %s", ld, expected)
	}
}
