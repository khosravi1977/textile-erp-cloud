package telegramreport

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
)

// mirrorRubika best-effort delivers the same report text to the Rubika bot
// (TEXTILE_RUBIKA_BOT_TOKEN / TEXTILE_RUBIKA_CHAT_ID). Empty config = disabled.
// Never fails the Telegram path.
func (s *Service) mirrorRubika(ctx context.Context, text string) {
	token := strings.TrimSpace(s.cfg.RubikaToken)
	chat := strings.TrimSpace(s.cfg.RubikaChat)
	if token == "" || chat == "" {
		return
	}
	payload, err := json.Marshal(map[string]any{"chat_id": chat, "text": text})
	if err != nil {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://botapi.rubika.ir/v3/"+token+"/sendMessage", bytes.NewReader(payload))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		log.Printf("rubika mirror send failed: %v", err)
		return
	}
	resp.Body.Close()
}
