package adapter

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"testing"
)

func TestMurmurClientUsesFixedLoopbackContract(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	received := make(chan NormalizedEvent, 1)
	server := &http.Server{Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.URL.Path != "/v1/events" ||
			request.Header.Get("Authorization") != "Bearer "+string(testToken) {
			t.Error("unexpected Cluster Murmur request")
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		var event NormalizedEvent
		if err := json.NewDecoder(request.Body).Decode(&event); err != nil {
			t.Error(err)
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		received <- event
		writer.WriteHeader(http.StatusAccepted)
	})}
	defer server.Close()
	go func() { _ = server.Serve(listener) }()

	client, err := NewMurmurClient(listener.Addr().(*net.TCPAddr).Port, testToken)
	if err != nil {
		t.Fatal(err)
	}
	event := NormalizedEvent{IdempotencyKey: "example-id", Type: "alert.firing"}
	if err := client.Submit(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	if actual := <-received; actual.IdempotencyKey != event.IdempotencyKey {
		t.Fatalf("unexpected event: %#v", actual)
	}
}
