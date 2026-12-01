package adapter

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestWebhookRouteLabelsCompatibility(t *testing.T) {
	baseline := &recordingSubmitter{}
	newTestHandler(t, baseline).ServeHTTP(httptest.NewRecorder(), webhookRequest(t, testPayload()))
	for _, tc := range []struct {
		name, extra string
		status      int
	}{
		{"absent", "", 202},
		{"null", `,"routeLabels":null`, 202},
		{"empty", `,"routeLabels":{}`, 202},
		{"ignored", `,"routeLabels":{"secret":"must-not-forward","severity":"critical"}`, 202},
		{"oversized", `,"routeLabels":{"key":"` + strings.Repeat("x", 4097) + `"}`, 400},
		{"empty key", `,"routeLabels":{"":"value"}`, 400},
		{"wrong type", `,"routeLabels":{"key":42}`, 400},
		{"unknown", `,"unrecognizedField":{}`, 400},
		{"duplicate", `,"routeLabels":{},"routeLabels":{}`, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, err := json.Marshal(testPayload())
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(body, &fields); err != nil {
				t.Fatal(err)
			}
			delete(fields, "routeLabels")
			body, err = json.Marshal(fields)
			if err != nil {
				t.Fatal(err)
			}
			body = append(body[:len(body)-1], []byte(tc.extra+"}")...)
			req := httptest.NewRequest(http.MethodPost, "https://adapter.example.invalid/api/v1/alerts", bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+string(testToken))
			req.Header.Set("Content-Type", "application/json")
			sub := &recordingSubmitter{}
			rec := httptest.NewRecorder()
			newTestHandler(t, sub).ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status=%d want=%d", rec.Code, tc.status)
			}
			if tc.status == 202 && !reflect.DeepEqual(sub.events, baseline.events) {
				t.Fatal("route metadata changed normalized events")
			}
			if tc.status == 400 && len(sub.events) != 0 {
				t.Fatal("rejected payload submitted an event")
			}
		})
	}
}
