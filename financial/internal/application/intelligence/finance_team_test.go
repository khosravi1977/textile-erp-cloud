package intelligence

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAnswerFinanceQuestionKeepsFactsOutOfModelControl(t *testing.T) {
	var requestBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" || r.Header.Get("Authorization") != "Bearer test-key" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &requestBody)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"answer_fa\":\"پاسخ آزمایشی\",\"key_findings_fa\":[\"نکته\"],\"warnings_fa\":[],\"suggested_questions_fa\":[\"سؤال بعدی\"],\"confidence\":\"medium\",\"needs_more_data_fa\":[]}"}}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`))
	}))
	defer server.Close()

	service := New(nil, Config{Enabled: true, APIKey: "test-key", BaseURL: server.URL, Model: "test-model", APIStyle: "chat_completions"}, server.Client())
	result, err := service.AnswerFinanceQuestion(context.Background(), 1, 2, "وضعیت نقد چطور است؟", []byte(`{"revision":7,"summary":{"cash_balance":1234}}`))
	if err != nil {
		t.Fatalf("provider answer failed: %v", err)
	}
	if result.Mode != "provider" || result.Answer.AnswerFA != "پاسخ آزمایشی" || result.TotalTokens != 15 {
		t.Fatalf("unexpected result: %+v", result)
	}
	messages, _ := requestBody["messages"].([]any)
	if len(messages) != 2 {
		t.Fatalf("provider must receive system and user messages: %#v", requestBody["messages"])
	}
	serialized, _ := json.Marshal(messages)
	if !strings.Contains(string(serialized), "وضعیت نقد چطور است؟") || !strings.Contains(string(serialized), `\"cash_balance\":1234`) {
		t.Fatalf("question or facts missing from provider request: %s", serialized)
	}
	system, _ := messages[0].(map[string]any)
	if system["role"] != "system" || !strings.Contains(system["content"].(string), "فقط از بسته واقعیت‌های JSON") {
		t.Fatalf("system must make facts authoritative: %#v", system)
	}
}
