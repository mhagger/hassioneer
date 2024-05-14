package lights

import (
	"encoding/json"
	"fmt"
	"time"

	ga "saml.dev/gome-assistant"
	"saml.dev/gome-assistant/websocket"
)

type Event struct {
	ID    int64  `json:"id"`
	Type  string `json:"type"`
	Event struct {
		EventType string               `json:"event_type"`
		Data      websocket.RawMessage `json:"data"`
		Origin    string               `json:"origin"`
		TimeFired string               `json:"time_fired"`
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

type HueSaturationColor [2]float64
type RGBColor [3]int
type XYColor [2]float64

type LightAttributes struct {
	MinColorTempKelvin int `json:"min_color_temp_kelvin,omitempty"`
	MaxColorTempKelvin int `json:"max_color_temp_kelvin,omitempty"`

	MinMireds int `json:"min_mireds,omitempty"`
	MaxMireds int `json:"max_mireds,omitempty"`

	SupportedColorModes *[]string `json:"supported_color_modes"`

	ColorMode       *string             `json:"color_mode"`
	Brightness      *int                `json:"brightness"` // 1-255
	ColorTempKelvin *int                `json:"color_temp_kelvin"`
	ColorTemp       *int                `json:"color_temp"`
	HSColor         *HueSaturationColor `json:"hs_color"`
	RGBColor        *RGBColor           `json:"rgb_color"`
	XYColor         *XYColor            `json:"xy_color"`

	OffWithTransition bool `json:"off_with_transition"`
	OffBrightness     *int `json:"off_brightness,omitempty"`

	Icon         *string `json:"icon,omitempty"`
	FriendlyName *string `json:"friendly_name,omitempty"`

	SupportedFeatures int `json:"supported_features"`
}

type Entity struct {
	EntityID    string          `json:"entity_id"`
	State       string          `json:"state"` // E.g., "on", "off"
	Attributes  LightAttributes `json:"attributes"`
	LastChanged string          `json:"last_changed"` // E.e., "2024-05-06T07:40:52.46033Z"
}

type CompressedEntityState struct {
	State       string          `json:"s"`
	Attributes  LightAttributes `json:"a"`
	Context     any             `json:"c"`
	LastChanged float64         `json:"lc"`
}

type CompressedEntityChange struct {
	Additions CompressedEntityState `json:"+,omitempty"`
	Removals  CompressedEntityState `json:"-,omitempty"`
}

type CompressedStateChangedMessage struct {
	websocket.BaseMessage
	Event struct {
		Added   map[string]CompressedEntityState  `json:"a,omitempty"`
		Changed map[string]CompressedEntityChange `json:"c,omitempty"`
		// What's stored for removals?
		//Removed map[string]FIXME `json:"r,omitempty"`
	} `json:"event"`
}
