package main

import (
	"net/http"
	"testing"
)

func TestOfflineSalonApiRequiresSessionAndValidDevice(t *testing.T) {
	_, mux, sessionToken := newLoadingTestApp(t)

	unauthorized := loadingRequest(t, mux, http.MethodPost, "/api/offline-salon/code-lease", "", map[string]any{
		"device_id": "device-001", "entity_type": "production_roll", "need": "ensure",
	})
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized code-lease status = %d, want %d", unauthorized.Code, http.StatusUnauthorized)
	}

	invalidDevice := loadingRequest(t, mux, http.MethodPost, "/api/offline-salon/code-lease", sessionToken, map[string]any{
		"device_id": "bad", "entity_type": "production_roll", "need": "ensure",
	})
	if invalidDevice.Code != http.StatusBadRequest {
		t.Fatalf("invalid device status = %d, want %d", invalidDevice.Code, http.StatusBadRequest)
	}
}
