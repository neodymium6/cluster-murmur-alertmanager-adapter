package adapter

import (
	"reflect"
	"strings"
	"testing"
)

func TestTransformProducesBoundedStaticEvent(t *testing.T) {
	events, dropped, err := Transform(testPayload(), testConfig())
	if err != nil {
		t.Fatal(err)
	}
	if dropped != 0 || len(events) != 1 {
		t.Fatalf("unexpected transform result: events=%d dropped=%d", len(events), dropped)
	}
	event := events[0]
	if event.Type != "alert.firing" || event.Source != "alertmanager" ||
		event.Subject != "example-component" || event.Group != "operations" ||
		event.OccurredAt != "2026-08-30T15:00:00.123456Z" {
		t.Fatalf("unexpected normalized event: %#v", event)
	}
	wantedFacts := map[string]any{
		"alert_name": "ExampleUnavailable",
		"state":      "firing",
		"summary":    "The example component is unavailable.",
	}
	if !reflect.DeepEqual(event.Facts, wantedFacts) || len(event.Labels) != 0 {
		t.Fatalf("unexpected facts or labels: %#v %#v", event.Facts, event.Labels)
	}
}

func TestTransformIsIdempotentAndResolvedIsDistinct(t *testing.T) {
	payload := testPayload()
	first, _, err := Transform(payload, testConfig())
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := Transform(payload, testConfig())
	if err != nil {
		t.Fatal(err)
	}
	if first[0].IdempotencyKey != second[0].IdempotencyKey {
		t.Fatal("exact retry changed idempotency key")
	}

	payload.Status = "resolved"
	payload.Alerts[0].Status = "resolved"
	payload.Alerts[0].EndsAt = "2026-08-30T15:05:00Z"
	resolved, _, err := Transform(payload, testConfig())
	if err != nil {
		t.Fatal(err)
	}
	if resolved[0].IdempotencyKey == first[0].IdempotencyKey || resolved[0].Type != "alert.resolved" {
		t.Fatal("resolved event did not receive a distinct identity")
	}
}

func TestTransformDropsUnknownAlert(t *testing.T) {
	payload := testPayload()
	payload.Alerts[0].Labels["alertname"] = "UnmappedAlert"
	events, dropped, err := Transform(payload, testConfig())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 || dropped != 1 {
		t.Fatalf("unexpected result: events=%d dropped=%d", len(events), dropped)
	}
}

func TestTransformRejectsTruncationAndInvalidResolvedTime(t *testing.T) {
	payload := testPayload()
	payload.TruncatedAlerts = 1
	if _, _, err := Transform(payload, testConfig()); err == nil {
		t.Fatal("expected truncated payload to be rejected")
	}

	payload = testPayload()
	payload.Status = "resolved"
	payload.Alerts[0].Status = "resolved"
	payload.Alerts[0].EndsAt = "2026-08-30T14:00:00Z"
	if _, _, err := Transform(payload, testConfig()); err == nil {
		t.Fatal("expected invalid resolved time to be rejected")
	}
}

func TestTransformBoundsNotificationReason(t *testing.T) {
	payload := testPayload()
	payload.NotificationReason = strings.Repeat("x", maxTransportString+1)
	if _, _, err := Transform(payload, testConfig()); err == nil {
		t.Fatal("expected oversized notification reason to be rejected")
	}
}
