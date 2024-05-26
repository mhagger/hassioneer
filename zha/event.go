package zha

import (
	"saml.dev/gome-assistant/websocket"
)

type DeviceID string

type Event struct {
	websocket.BaseEvent
	Data struct {
		ClusterID  int64    `json:"cluster_id"`
		DeviceID   DeviceID `json:"device_id"`
		DeviceIEEE string   `json:"device_ieee"`
		EndpointID int64    `json:"endpoint_id"`

		Command string  `json:"command"`
		Args    []int64 `json:"args"`

		Params struct {
			MoveMode        int64 `json:"move_mode"`
			OptionsMask     int64 `json:"options_mask"`
			OptionsOverride int64 `json:"options_override"`
			Rate            int64 `json:"rate"`
		} `json:"params"`
		UniqueID string `json:"unique_id"`
	}
}
