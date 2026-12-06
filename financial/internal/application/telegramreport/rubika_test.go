package telegramreport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// TestRubikaMirrorSendsOnlyToTheRecipientDestination proves that a report goes
// to the Rubika chat stored on its own recipient, never to a shared chat.
func TestRubikaMirrorSendsOnlyToTheRecipientDestination(t *testing.T) {
	const token = "CCECBJ0WTROWKUCJRLNRKUAFAEIIIPUVYHXPOARSOIWOCIFJNZERQUIXENTYZCQZ"
	const destination = "b0e3mA0zPj0a516e261772d83aa9ed4f"

	var path atomic.Value
	var body atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		path.Store(r.URL.Path)
		body.Store(payload)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "OK"})
	}))
	defer server.Close()

	service := New(nil, Config{RubikaToken: token, RubikaAPIBase: server.URL})
	service.rubikaDest = func(_ context.Context, companyID, recipientID int64) (string, error) {
		if companyID != 2 || recipientID != 7 {
			t.Fatalf("lookup ran for the wrong scope: company=%d recipient=%d", companyID, recipientID)
		}
		return destination, nil
	}
	sent, err := service.mirrorRubika(context.Background(), 2, 7, "گزارش روزانه تولید")
	if err != nil {
		t.Fatalf("mirrorRubika failed: %v", err)
	}
	if !sent {
		t.Fatal("mirrorRubika did not report a delivery")
	}
	if got := path.Load(); got != "/"+token+"/sendMessage" {
		t.Fatalf("unexpected Rubika endpoint: %v", got)
	}
	payload, _ := body.Load().(map[string]any)
	if payload["chat_id"] != destination {
		t.Fatalf("report went to the wrong chat: %#v", payload["chat_id"])
	}
}

// TestRubikaMirrorNeverSendsForAnotherCompany locks the isolation guarantee: a
// company whose recipients have no Rubika destination sends nothing, even
// though another company on the same database does have one.
func TestRubikaMirrorNeverSendsForAnotherCompany(t *testing.T) {
	const token = "CCECBJ0WTROWKUCJRLNRKUAFAEIIIPUVYHXPOARSOIWOCIFJNZERQUIXENTYZCQZ"

	var requests int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&requests, 1)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "OK"})
	}))
	defer server.Close()

	service := New(nil, Config{RubikaToken: token, RubikaAPIBase: server.URL})
	service.rubikaDest = func(_ context.Context, companyID, recipientID int64) (string, error) {
		if companyID == 2 {
			return "b0e3mA0zPj0a516e261772d83aa9ed4f", nil
		}
		return "", nil
	}
	sent, err := service.mirrorRubika(context.Background(), 60, 9, "گزارش روزانه تولید")
	if err != nil {
		t.Fatalf("mirrorRubika failed: %v", err)
	}
	if sent {
		t.Fatal("report leaked to a company with no Rubika destination")
	}
	if got := atomic.LoadInt64(&requests); got != 0 {
		t.Fatalf("expected no Rubika requests, got %d", got)
	}
}

// TestRubikaMirrorIsDisabledWithoutToken keeps Rubika optional: no token means
// the mirror silently stays off and the Telegram path is untouched.
func TestRubikaMirrorIsDisabledWithoutToken(t *testing.T) {
	var requests int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&requests, 1)
	}))
	defer server.Close()

	service := New(nil, Config{RubikaAPIBase: server.URL})
	service.rubikaDest = func(_ context.Context, _, _ int64) (string, error) {
		return "b0e3mA0zPj0a516e261772d83aa9ed4f", nil
	}
	sent, err := service.mirrorRubika(context.Background(), 2, 7, "گزارش")
	if err != nil || sent {
		t.Fatalf("disabled Rubika mirror must be a no-op: sent=%v err=%v", sent, err)
	}
	if atomic.LoadInt64(&requests) != 0 {
		t.Fatal("disabled Rubika mirror sent a request")
	}
}

func TestValidRubikaChatID(t *testing.T) {
	valid := []string{"b0e3mA0zPj0a516e261772d83aa9ed4f", "72414132", "group-1_test"}
	for _, value := range valid {
		if !validRubikaChatID(value) {
			t.Fatalf("valid Rubika chat id rejected: %q", value)
		}
	}
	for _, value := range []string{"", " ", "https://rubika.ir/x", "a b", "a/b", "بدون"} {
		if validRubikaChatID(value) {
			t.Fatalf("invalid Rubika chat id accepted: %q", value)
		}
	}
}
