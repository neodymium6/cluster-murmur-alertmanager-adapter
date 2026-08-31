package adapter

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

func Transform(payload AlertmanagerPayload, config Config) ([]NormalizedEvent, int, error) {
	if err := payload.Validate(); err != nil {
		return nil, 0, err
	}
	if err := config.Validate(); err != nil {
		return nil, 0, err
	}

	events := make([]NormalizedEvent, 0, len(payload.Alerts))
	dropped := 0
	for _, alert := range payload.Alerts {
		mapping, exists := config.Alerts[alert.Labels["alertname"]]
		if !exists || !contains(mapping.Severities, alert.Labels["severity"]) {
			dropped++
			continue
		}
		event, err := transformAlert(alert, config.Source, mapping)
		if err != nil {
			return nil, 0, err
		}
		events = append(events, event)
	}
	return events, dropped, nil
}

func transformAlert(alert Alert, source string, mapping AlertMapping) (NormalizedEvent, error) {
	startsAt, err := time.Parse(time.RFC3339Nano, alert.StartsAt)
	if err != nil {
		return NormalizedEvent{}, errors.New("invalid alert start time")
	}

	status := alert.Status
	occurredAt := startsAt
	if status == "resolved" {
		endsAt, err := time.Parse(time.RFC3339Nano, alert.EndsAt)
		if err != nil || endsAt.Before(startsAt) {
			return NormalizedEvent{}, errors.New("invalid alert end time")
		}
		occurredAt = endsAt
	}

	return NormalizedEvent{
		IdempotencyKey: eventIdentity(alert.Fingerprint, startsAt, status),
		Type:           "alert." + status,
		Source:         source,
		Subject:        mapping.Subject,
		Group:          mapping.Group,
		Severity:       alert.Labels["severity"],
		OccurredAt:     occurredAt.UTC().Truncate(time.Microsecond).Format("2006-01-02T15:04:05.000000Z"),
		Facts: map[string]any{
			"alert_name": alert.Labels["alertname"],
			"state":      status,
			"summary":    mapping.Summary,
		},
		Labels: map[string]string{},
	}, nil
}

func eventIdentity(fingerprint string, startsAt time.Time, status string) string {
	canonical := strings.ToLower(fingerprint) + "\x00" + startsAt.UTC().Format(time.RFC3339Nano) + "\x00" + status
	digest := sha256.Sum256([]byte(canonical))
	return "am-" + hex.EncodeToString(digest[:])
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
