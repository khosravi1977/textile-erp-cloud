package main

import (
	"fmt"
	"net/http"
	"strings"
)

const (
	labelHeaderSettingKey = "label_header"
	defaultLabelHeader    = "بافندگی پرگل"
	labelHeaderMaxRunes   = 60
)

// labelSettings exposes and stores the printable label header for the current
// tenant. Only the header text is configurable; the label layout, sizes and
// fields stay fixed. An empty header means the label prints without a name.
func (a *app) labelSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		header := defaultLabelHeader
		var stored string
		if err := a.queryRow(`SELECT COALESCE(setting_value,'') FROM app_settings WHERE setting_key=?`, labelHeaderSettingKey).Scan(&stored); err == nil {
			header = stored
		}
		writeJSON(w, record{"success": true, "header": header, "default_header": defaultLabelHeader})
	case http.MethodPost:
		var p struct {
			Header string `json:"header"`
		}
		if !decode(w, r, &p) {
			return
		}
		header := strings.TrimSpace(p.Header)
		if len([]rune(header)) > labelHeaderMaxRunes {
			fail(w, http.StatusBadRequest, fmt.Sprintf("عنوان هدر لیبل نباید بیشتر از %d نویسه باشد", labelHeaderMaxRunes))
			return
		}
		if _, err := a.exec(`INSERT INTO app_settings (setting_key,setting_value,updated_at) VALUES (?,?,datetime('now','localtime'))
			ON CONFLICT(setting_key) DO UPDATE SET setting_value=excluded.setting_value, updated_at=excluded.updated_at`, labelHeaderSettingKey, header); err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, record{"success": true, "header": header, "default_header": defaultLabelHeader})
	default:
		fail(w, http.StatusMethodNotAllowed, "این روش درخواست پشتیبانی نمی‌شود")
	}
}
