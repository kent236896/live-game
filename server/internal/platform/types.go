package platform

import (
	"encoding/json"
	"errors"
	"regexp"
)

var ID = regexp.MustCompile("^[a-z0-9_-]{1,48}$")
var Invalid = errors.New("invalid command")

type Command struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	UID    string `json:"uid"`
	Name   string `json:"name"`
	Text   string `json:"text"`
	Count  int    `json:"count"`
	Rounds int    `json:"rounds"`
	Boost  int    `json:"boost"`
	Match  string `json:"match"`
	Round  int    `json:"round"`
}
type Result struct {
	State json.RawMessage `json:"state"`
	Wait  int64           `json:"wait"`
	Error string          `json:"error,omitempty"`
}
type Engine func(json.RawMessage, Command, int64) (Result, error)
type Registry map[string]Engine
type Snapshot struct {
	Key     string          `gorm:"column:room_key;primaryKey;size:150" json:"key"`
	Version int64           `json:"version"`
	At      int64           `json:"at"`
	Due     int64           `gorm:"index" json:"due"`
	State   json.RawMessage `gorm:"type:longblob" json:"state"`
}

func (Snapshot) TableName() string { return "lg_rooms" }

type Event struct {
	Room    string          `gorm:"primaryKey;size:150" json:"room"`
	ID      string          `gorm:"primaryKey;size:72" json:"id"`
	Version int64           `json:"version"`
	At      int64           `json:"at"`
	Kind    string          `gorm:"size:16" json:"kind"`
	Body    json.RawMessage `gorm:"type:blob" json:"body"`
}

func (Event) TableName() string { return "lg_events" }
