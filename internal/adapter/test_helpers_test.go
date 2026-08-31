package adapter

func testConfig() Config {
	return Config{
		Version: 1,
		Source:  "alertmanager",
		Alerts: map[string]AlertMapping{
			"ExampleUnavailable": {
				Subject:    "example-component",
				Group:      "operations",
				Summary:    "The example component is unavailable.",
				Severities: []string{"warning", "critical"},
			},
		},
	}
}

func testPayload() AlertmanagerPayload {
	return AlertmanagerPayload{
		Version:            "4",
		GroupKey:           "{}:{alertname=\"ExampleUnavailable\"}",
		TruncatedAlerts:    0,
		Status:             "firing",
		Receiver:           "example-receiver",
		GroupLabels:        map[string]string{"alertname": "ExampleUnavailable"},
		CommonLabels:       map[string]string{"severity": "warning"},
		CommonAnnotations:  map[string]string{"summary": "untrusted and ignored"},
		ExternalURL:        "https://alertmanager.example.invalid/",
		NotificationReason: "firing",
		Alerts: []Alert{
			{
				Status: "firing",
				Labels: map[string]string{
					"alertname": "ExampleUnavailable",
					"severity":  "warning",
					"secret":    "must-not-be-forwarded",
				},
				Annotations:  map[string]string{"description": "untrusted and ignored"},
				StartsAt:     "2026-08-30T15:00:00.123456789Z",
				EndsAt:       "0001-01-01T00:00:00Z",
				GeneratorURL: "https://prometheus.example.invalid/graph",
				Fingerprint:  "0123456789abcdef",
			},
		},
	}
}
