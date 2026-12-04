package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

// The label header dropdown is fed from the editable basic-data list, so a
// title added in the basic info tab is immediately selectable, renaming it
// keeps the header that the label prints in sync, and archiving it only hides
// the option without silently changing an already chosen label header.
func TestLabelHeaderListFeedsSettingAndFollowsRename(t *testing.T) {
	application := newBeamFormulaTestApp(t)

	list := func() []lookupItem {
		t.Helper()
		response := httptest.NewRecorder()
		application.lookups(response, httptest.NewRequest(http.MethodGet, "/api/lookups", nil))
		var payload map[string][]lookupItem
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode lookups: %v", err)
		}
		return payload["labelHeaders"]
	}
	basic := func(method, body string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, "/api/basic/labelHeaders", bytes.NewBufferString(body))
		response := httptest.NewRecorder()
		application.basic(response, request)
		return response
	}
	currentHeader := func() string {
		t.Helper()
		response := httptest.NewRecorder()
		application.labelSettings(response, httptest.NewRequest(http.MethodGet, "/api/label-settings", nil))
		var payload struct {
			Header string `json:"header"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode label settings: %v", err)
		}
		return payload.Header
	}
	setHeader := func(header string) {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, "/api/label-settings", bytes.NewBufferString(`{"header":"`+header+`"}`))
		response := httptest.NewRecorder()
		application.labelSettings(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("set label header: %d %s", response.Code, response.Body.String())
		}
	}

	// The historical default is seeded so the dropdown is never empty on a
	// fresh tenant and existing labels keep their printed name.
	seeded := list()
	if len(seeded) != 1 || seeded[0].Name != defaultLabelHeader {
		t.Fatalf("default label header list = %#v", seeded)
	}

	created := basic(http.MethodPost, `{"name":"نساجی اطلس"}`)
	if created.Code != http.StatusOK {
		t.Fatalf("add label header: %d %s", created.Code, created.Body.String())
	}
	var added lookupItem
	for _, item := range list() {
		if item.Name == "نساجی اطلس" {
			added = item
		}
	}
	if added.ID == 0 {
		t.Fatalf("added header missing from lookups: %#v", list())
	}

	setHeader(added.Name)

	if renamed := basic(http.MethodPut, `{"id":`+strconv.FormatInt(added.ID, 10)+`,"name":"نساجی اطلس نو"}`); renamed.Code != http.StatusOK {
		t.Fatalf("rename label header: %d %s", renamed.Code, renamed.Body.String())
	}
	if got := currentHeader(); got != "نساجی اطلس نو" {
		t.Fatalf("printed header after rename = %q, want the new title", got)
	}

	if archived := basic(http.MethodDelete, `{"id":`+strconv.FormatInt(added.ID, 10)+`}`); archived.Code != http.StatusOK {
		t.Fatalf("archive label header: %d %s", archived.Code, archived.Body.String())
	}
	for _, item := range list() {
		if item.Name == "نساجی اطلس نو" {
			t.Fatalf("archived header still offered in the dropdown: %#v", item)
		}
	}
	if got := currentHeader(); got != "نساجی اطلس نو" {
		t.Fatalf("archiving a title changed the printed header: %q", got)
	}
}
