package adapter

import (
	"errors"
	"regexp"
	"unicode/utf8"
)

const (
	maxAlertCount      = 32
	maxMapEntries      = 128
	maxMapKeyBytes     = 256
	maxMapValueBytes   = 4096
	maxTransportString = 4096
)

var fingerprintPattern = regexp.MustCompile(`^[0-9a-fA-F]{16,128}$`)

type AlertmanagerPayload struct {
	Version            string            `json:"version"`
	GroupKey           string            `json:"groupKey"`
	TruncatedAlerts    uint64            `json:"truncatedAlerts"`
	Status             string            `json:"status"`
	Receiver           string            `json:"receiver"`
	GroupLabels        map[string]string `json:"groupLabels"`
	CommonLabels       map[string]string `json:"commonLabels"`
	CommonAnnotations  map[string]string `json:"commonAnnotations"`
	RouteLabels        map[string]string `json:"routeLabels"`
	ExternalURL        string            `json:"externalURL"`
	NotificationReason string            `json:"notification_reason"`
	Alerts             []Alert           `json:"alerts"`
}

type Alert struct {
	Status       string            `json:"status"`
	Labels       map[string]string `json:"labels"`
	Annotations  map[string]string `json:"annotations"`
	StartsAt     string            `json:"startsAt"`
	EndsAt       string            `json:"endsAt"`
	GeneratorURL string            `json:"generatorURL"`
	Fingerprint  string            `json:"fingerprint"`
}

type NormalizedEvent struct {
	IdempotencyKey string            `json:"idempotency_key"`
	Type           string            `json:"type"`
	Source         string            `json:"source"`
	Subject        string            `json:"subject"`
	Group          string            `json:"group"`
	Severity       string            `json:"severity"`
	OccurredAt     string            `json:"occurred_at"`
	Facts          map[string]any    `json:"facts"`
	Labels         map[string]string `json:"labels"`
}

func (payload AlertmanagerPayload) Validate() error {
	if payload.Version != "4" || (payload.Status != "firing" && payload.Status != "resolved") ||
		!validTransportString(payload.GroupKey) || !validTransportString(payload.Receiver) ||
		!validTransportString(payload.ExternalURL) || !validTransportString(payload.NotificationReason) ||
		payload.TruncatedAlerts != 0 ||
		len(payload.Alerts) == 0 || len(payload.Alerts) > maxAlertCount ||
		!validStringMap(payload.GroupLabels) || !validStringMap(payload.CommonLabels) ||
		!validStringMap(payload.CommonAnnotations) || !validStringMap(payload.RouteLabels) {
		return errors.New("invalid Alertmanager payload")
	}
	for _, alert := range payload.Alerts {
		if err := alert.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func (alert Alert) Validate() error {
	if (alert.Status != "firing" && alert.Status != "resolved") ||
		!validStringMap(alert.Labels) || !validStringMap(alert.Annotations) ||
		!validTransportString(alert.StartsAt) || !validTransportString(alert.EndsAt) ||
		!validTransportString(alert.GeneratorURL) ||
		!fingerprintPattern.MatchString(alert.Fingerprint) {
		return errors.New("invalid Alertmanager alert")
	}
	if !alertNamePattern.MatchString(alert.Labels["alertname"]) {
		return errors.New("invalid Alertmanager alert name")
	}
	severity := alert.Labels["severity"]
	if severity != "info" && severity != "warning" && severity != "critical" {
		return errors.New("invalid Alertmanager severity")
	}
	return nil
}

func validStringMap(values map[string]string) bool {
	if len(values) > maxMapEntries {
		return false
	}
	for key, value := range values {
		if len(key) == 0 || len(key) > maxMapKeyBytes || !utf8.ValidString(key) ||
			len(value) > maxMapValueBytes || !utf8.ValidString(value) {
			return false
		}
	}
	return true
}

func validTransportString(value string) bool {
	return len(value) <= maxTransportString && utf8.ValidString(value)
}
