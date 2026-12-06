package telegramreport

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"

	"github.com/erpsystem/textile-erp/internal/infrastructure/persistence/postgres"
)

// defaultRubikaAPIBase is the Rubika Bot API root. Config.RubikaAPIBase
// (TEXTILE_RUBIKA_API_BASE) overrides it so tests can target a local server.
const defaultRubikaAPIBase = "https://botapi.rubika.ir/v3"

// rubikaChatIDPattern matches the identifiers the Rubika Bot API accepts.
var rubikaChatIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,160}$`)

// maxRubikaResponseBytes caps how much of a Rubika response is read.
const maxRubikaResponseBytes = 4096

// mirrorRubika delivers one recipient's report text to Rubika. The destination
// lives on that recipient, inside the same company, so a company report can
// never reach another tenant's chat. It returns whether a message was sent.
// Missing token, missing destination, or a bad destination simply disables
// Rubika for that recipient; the Telegram path is never blocked.
func (s *Service) mirrorRubika(ctx context.Context, companyID, recipientID int64, text string) (bool, error) {
	if s == nil || strings.TrimSpace(text) == "" {
		return false, nil
	}
	if strings.TrimSpace(s.cfg.RubikaToken) == "" {
		return false, nil
	}
	chatID, err := s.rubikaDestination(ctx, companyID, recipientID)
	if err != nil {
		log.Printf("rubika destination lookup failed for company %d recipient %d: %v", companyID, recipientID, err)
		return false, err
	}
	if chatID == "" {
		return false, nil
	}
	if err := s.sendRubikaMessage(ctx, chatID, text); err != nil {
		log.Printf("rubika mirror send failed: %v", err)
		return false, err
	}
	return true, nil
}

// rubikaDestination resolves the Rubika chat configured for one report
// recipient. The lookup is scoped to the recipient's own company, so two
// tenants can never share a destination by accident.
func (s *Service) rubikaDestination(ctx context.Context, companyID, recipientID int64) (string, error) {
	if s.rubikaDest != nil {
		return s.rubikaDest(ctx, companyID, recipientID)
	}
	if s.db == nil {
		return "", nil
	}
	return postgres.WithCompanySession(ctx, s.db, companyID, func(q postgres.SessionQueryable) (string, error) {
		var value sql.NullString
		err := q.QueryRowContext(ctx, `
			SELECT rubika_chat_id FROM telegram_report_recipients
			WHERE company_id=$1 AND id=$2
		`, companyID, recipientID).Scan(&value)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		chatID := strings.TrimSpace(value.String)
		if chatID == "" || !validRubikaChatID(chatID) {
			return "", nil
		}
		return chatID, nil
	})
}

// validRubikaChatID guards a destination before it is stored or used, so no
// arbitrary value can be pasted into the report request.
func validRubikaChatID(value string) bool {
	return rubikaChatIDPattern.MatchString(strings.TrimSpace(value))
}

// mirrorTestRubika sends the manual test pair to one recipient's Rubika
// destination and reports how many messages actually left.
func (s *Service) mirrorTestRubika(ctx context.Context, companyID, recipientID int64, texts ...string) (int, error) {
	sent := 0
	var firstErr error
	for _, text := range texts {
		if ok, err := s.mirrorRubika(ctx, companyID, recipientID, text); err != nil {
			if firstErr == nil {
				firstErr = err
			}
		} else if ok {
			sent++
		}
	}
	return sent, firstErr
}

// sendRubikaMessage posts the report text to exactly one Rubika chat.
func (s *Service) sendRubikaMessage(ctx context.Context, chatID, text string) error {
	token := strings.TrimSpace(s.cfg.RubikaToken)
	if token == "" {
		return nil
	}
	chatID = strings.TrimSpace(chatID)
	if !validRubikaChatID(chatID) {
		return errors.New("invalid rubika chat id")
	}
	if s.client == nil {
		return errors.New("rubika http client is not configured")
	}
	payload, err := json.Marshal(map[string]any{"chat_id": chatID, "text": text})
	if err != nil {
		return err
	}
	base := strings.TrimRight(strings.TrimSpace(s.cfg.RubikaAPIBase), "/")
	if base == "" {
		base = defaultRubikaAPIBase
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost,
		base+"/"+token+"/sendMessage", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := s.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, maxRubikaResponseBytes))
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return errors.New("rubika sendMessage HTTP " + response.Status)
	}
	var parsed struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(body, &parsed); err == nil &&
		parsed.Status != "" && !strings.EqualFold(parsed.Status, "OK") {
		return errors.New("rubika sendMessage status " + parsed.Status)
	}
	return nil
}
