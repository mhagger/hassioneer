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

type EventEntityIDs []string

func (eids *EventEntityIDs) UnmarshalJSON(b []byte) error {
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		*eids = []string{one}
		return nil
	}

	var many []string
	if err := json.Unmarshal(b, &many); err == nil {
		*eids = many
		return nil
	}

	return fmt.Errorf("invalid entity IDs: %s", string(b))
}

type EventTargets struct {
	EntityIDs EventEntityIDs `json:"entity_id"`
}

func (ets EventTargets) Targets() []ga.Target {
	targets := make([]ga.Target, 0, len(ets.EntityIDs))
	for _, eid := range ets.EntityIDs {
		targets = append(targets, ga.EntityTarget(eid))
	}
	return targets
}

type EventData struct {
	Action  string       `json:"action"`
	Targets EventTargets `json:"target"`
}

type LightOnEventData struct {
	EventData
}

// FIXME: support days (which are an optional feature; see https://www.home-assistant.io/docs/blueprint/selectors/#duration-selector).
type Duration struct {
	Hours   int `json:"hours"`
	Minutes int `json:"minutes"`
	Seconds int `json:"seconds"`
}

func (d Duration) ToDuration() time.Duration {
	return (time.Duration(d.Hours)*time.Hour +
		time.Duration(d.Minutes)*time.Minute +
		time.Duration(d.Seconds)*time.Second)
}

type LightOnTemporarilyEventData struct {
	EventData
	Duration Duration `json:"duration"`
}

type LightOffEventData struct {
	EventData
}

type LightBrightnessChangeData struct {
	Step float64 `json:"step"`
}

type LightColorChangeData struct {
	Step float64 `json:"step"`
}
