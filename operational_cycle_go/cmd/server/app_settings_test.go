package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLabelHeaderSettingDefaultsUpdatesAndClears(t *testing.T) {
	application := newBeamFormulaTestApp(t)

	// Before any edit the historical hard-coded header is reported so
	// existing tenants keep printing identical labels after the update.
	defaults := httptest.NewRecorder()
	application.labelHeaderSetting(defaults, httptest.NewRequest(http.MethodGet, "/api/settings/label-header", nil))
	if defaults.Code != http.StatusOK {
		t.Fatalf("default header read failed: %d", defaults.Code)
	}
	if !strings.Contains(defaults.Body.String(), `"label_header":"بافندگی پرگل"`) {
		t.Fatalf("expected default header, got %s", defaults.Body.String())
	}

	// A tenant sets its own header.
	set := httptest.NewRecorder()
	application.labelHeaderSetting(set, httptest.NewRequest(http.MethodPost, "/api/settings/label-header", strings.NewReader(`{"value":"نساجی اطلس"}`)))
	if set.Code != http.StatusOK {
		t.Fatalf("header update failed: %d %s", set.Code, set.Body.String())
	}

	afterSet := httptest.NewRecorder()
	application.labelHeaderSetting(afterSet, httptest.NewRequest(http.MethodGet, "/api/settings/label-header", nil))
	if !strings.Contains(afterSet.Body.String(), `"label_header":"نساجی اطلس"`) {
		t.Fatalf("expected updated header, got %s", afterSet.Body.String())
	}

	// Setting an empty value means the label prints without a name.
	clear := httptest.NewRecorder()
	application.labelHeaderSetting(clear, httptest.NewRequest(http.MethodPost, "/api/settings/label-header", strings.NewReader(`{"value":"   "}`)))
	if clear.Code != http.StatusOK {
		t.Fatalf("header clear failed: %d %s", clear.Code, clear.Body.String())
	}
	if !strings.Contains(clear.Body.String(), `"label_header":""`) {
		t.Fatalf("expected cleared header, got %s", clear.Body.String())
	}
	afterClear := httptest.NewRecorder()
	application.labelHeaderSetting(afterClear, httptest.NewRequest(http.MethodGet, "/api/settings/label-header", nil))
	if !strings.Contains(afterClear.Body.String(), `"label_header":""`) {
		t.Fatalf("expected empty header to persist, got %s", afterClear.Body.String())
	}

	// Overlong headers are rejected.
	tooLong := httptest.NewRecorder()
	application.labelHeaderSetting(tooLong, httptest.NewRequest(http.MethodPost, "/api/settings/label-header", strings.NewReader(`{"value":"`+strings.Repeat("ن", 61)+`"}`)))
	if tooLong.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for overlong header, got %d", tooLong.Code)
	}
}
