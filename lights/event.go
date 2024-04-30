package lights

import (
	"encoding/json"
	"fmt"
	"time"

	ga "saml.dev/gome-assistant"
)

type Event struct {
	ID    int64  `json:"id"`
	Type  string `json:"type"`
	Event struct {
		EventType string          `json:"event_type"`
		Data      json.RawMessage `json:"data"`
		Origin    string          `json:"origin"`
		TimeFired string          `json:"time_fired"`
		Context   struct {
			ID       string  `json:"id"`
			ParentID *string `json:"parent_id"`
			UserID   *string `json:"user_id"`
		} `json:"context"`
	} `json:"event"`
}

type EventData struct {
	Action string    `json:"action"`
	Target ga.Target `json:"target"`
}

type LightOnEventData struct {
	EventData
}

type Duration struct {
	time.Duration
}

func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.Duration.String())
}

func (d *Duration) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("unmarshaling duration as string: %w", err)
	}

	td, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("unmarshaling duration from string: %w", err)
	}

	d.Duration = td
	return nil
}

type LightOnTemporarilyEventData struct {
	EventData
	Duration Duration `json:"duration"`
}

type LightOffEventData struct {
	EventData
}
