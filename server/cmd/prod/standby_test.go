package main

import (
	"net/http/httptest"
	"testing"

	"livegame/internal/admin"
)

func TestEnabledAppIDs(t *testing.T) {
	apps := []admin.App{
		{Enabled: true, OfficialAppID: "one"},
		{Enabled: false, OfficialAppID: "off"},
		{Enabled: true},
		{Enabled: true, OfficialAppID: "two"},
	}
	if enabledAppIDs(apps) != "one,two" || enabledAppIDs(apps[1:3]) != "" {
		t.Fatal("unexpected platform application selection")
	}
}

func TestStandby(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/healthz", 200},
		{"GET", "/readyz", 503},
		{"POST", "/v1/session", 503},
		{"POST", "/douyin/apps/one/live_data", 503},
	} {
		w := httptest.NewRecorder()
		standbyHandler(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.status {
			t.Errorf("%s got %d", tc.path, w.Code)
		}
	}
}
