package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"
)

const (
	murmurRequestTimeout = 5 * time.Second
	murmurResponseLimit  = 1024
)

type EventSubmitter interface {
	Submit(context.Context, NormalizedEvent) error
}

type MurmurClient struct {
	endpoint string
	token    string
	client   *http.Client
}

func NewMurmurClient(port int, token []byte) (*MurmurClient, error) {
	if port < 1 || port > 65535 || len(token) < 32 || len(token) > maxTokenBytes {
		return nil, errors.New("invalid Cluster Murmur client settings")
	}
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	dialer := &net.Dialer{Timeout: time.Second, KeepAlive: -1}
	transport := &http.Transport{
		Proxy:             nil,
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, network, requested string) (net.Conn, error) {
			if network != "tcp" || requested != address {
				return nil, errors.New("non-loopback destination rejected")
			}
			return dialer.DialContext(ctx, "tcp4", address)
		},
	}
	return &MurmurClient{
		endpoint: "http://" + address + "/v1/events",
		token:    string(token),
		client: &http.Client{
			Transport: transport,
			Timeout:   murmurRequestTimeout,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func (client *MurmurClient) Submit(ctx context.Context, event NormalizedEvent) error {
	body, err := json.Marshal(event)
	if err != nil {
		return errors.New("event encoding failed")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, client.endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("event request failed")
	}
	request.Header.Set("Authorization", "Bearer "+client.token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Connection", "close")

	response, err := client.client.Do(request)
	if err != nil {
		return errors.New("event submission unavailable")
	}
	defer response.Body.Close()
	read, err := io.ReadAll(io.LimitReader(response.Body, murmurResponseLimit+1))
	if err != nil || len(read) > murmurResponseLimit {
		return errors.New("invalid Cluster Murmur response")
	}
	if response.StatusCode != http.StatusAccepted {
		return fmt.Errorf("Cluster Murmur rejected event with status class %dxx", response.StatusCode/100)
	}
	return nil
}
