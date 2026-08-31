package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

var testToken = []byte("0123456789abcdef0123456789abcdef")

type recordingSubmitter struct {
	mu     sync.Mutex
	events []NormalizedEvent
	err    error
}

func (submitter *recordingSubmitter) Submit(_ context.Context, event NormalizedEvent) error {
	submitter.mu.Lock()
	defer submitter.mu.Unlock()
	submitter.events = append(submitter.events, event)
	return submitter.err
}

func newTestHandler(t *testing.T, submitter EventSubmitter) *WebhookHandler {
	t.Helper()
	handler, err := NewWebhookHandler(testConfig(), testToken, submitter, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func webhookRequest(t *testing.T, payload AlertmanagerPayload) *http.Request {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "https://adapter.example.invalid/api/v1/alerts", bytes.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+string(testToken))
	request.Header.Set("Content-Type", "application/json")
	return request
}

func TestWebhookAcceptsMappedAlert(t *testing.T) {
	submitter := &recordingSubmitter{}
	recorder := httptest.NewRecorder()
	newTestHandler(t, submitter).ServeHTTP(recorder, webhookRequest(t, testPayload()))
	if recorder.Code != http.StatusAccepted || len(submitter.events) != 1 {
		t.Fatalf("unexpected response or submit count: status=%d events=%d", recorder.Code, len(submitter.events))
	}
}

func TestWebhookAuthenticationHappensBeforeBodyRead(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "https://adapter.example.invalid/api/v1/alerts", nil)
	request.Body = &failingReader{}
	request.ContentLength = 100
	recorder := httptest.NewRecorder()
	newTestHandler(t, &recordingSubmitter{}).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}
}

type failingReader struct{}

func (*failingReader) Read([]byte) (int, error) { panic("body read before authentication") }
func (*failingReader) Close() error             { return nil }

func TestWebhookDropsUnknownAlert(t *testing.T) {
	payload := testPayload()
	payload.Alerts[0].Labels["alertname"] = "UnknownAlert"
	submitter := &recordingSubmitter{}
	recorder := httptest.NewRecorder()
	newTestHandler(t, submitter).ServeHTTP(recorder, webhookRequest(t, payload))
	if recorder.Code != http.StatusAccepted || len(submitter.events) != 0 {
		t.Fatalf("unexpected response or submit count: status=%d events=%d", recorder.Code, len(submitter.events))
	}
}

func TestWebhookRetriesOnSubmissionFailure(t *testing.T) {
	recorder := httptest.NewRecorder()
	newTestHandler(t, &recordingSubmitter{err: errors.New("unavailable")}).ServeHTTP(recorder, webhookRequest(t, testPayload()))
	if recorder.Code != http.StatusBadGateway {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}
}

func TestWebhookRejectsInvalidTransportAndJSON(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		contentType string
		status      int
	}{
		{name: "unknown JSON field", body: `{"unexpected":true}`, contentType: "application/json", status: http.StatusBadRequest},
		{name: "duplicate JSON key", body: `{"version":"4","version":"4"}`, contentType: "application/json", status: http.StatusBadRequest},
		{name: "content type parameter", body: `{}`, contentType: "application/json; charset=utf-8", status: http.StatusUnsupportedMediaType},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "https://adapter.example.invalid/api/v1/alerts", bytes.NewBufferString(test.body))
			request.Header.Set("Authorization", "Bearer "+string(testToken))
			request.Header.Set("Content-Type", test.contentType)
			recorder := httptest.NewRecorder()
			newTestHandler(t, &recordingSubmitter{}).ServeHTTP(recorder, request)
			if recorder.Code != test.status {
				t.Fatalf("unexpected status: %d", recorder.Code)
			}
		})
	}
}

func TestProbes(t *testing.T) {
	handler := newTestHandler(t, &recordingSubmitter{})
	for _, path := range []string{"/livez", "/readyz"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "https://adapter.example.invalid"+path, nil))
		if recorder.Code != http.StatusNoContent {
			t.Fatalf("unexpected status for %s: %d", path, recorder.Code)
		}
	}
	handler.SetReady(false)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "https://adapter.example.invalid/readyz", nil))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("unexpected not-ready status: %d", recorder.Code)
	}
}
