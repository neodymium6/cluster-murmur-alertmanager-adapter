package adapter

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	maxRequestBytes      = 256 * 1024
	maxConcurrentWebhook = 8
	maxConnections       = 16
	maxRequestsPerSecond = 20
)

type WebhookHandler struct {
	config    Config
	auth      tokenAuthenticator
	submitter EventSubmitter
	logger    *slog.Logger
	ready     atomic.Bool
	semaphore chan struct{}
	limiter   *fixedWindowLimiter
}

func NewWebhookHandler(config Config, inboundToken []byte, submitter EventSubmitter, logger *slog.Logger) (*WebhookHandler, error) {
	if err := config.Validate(); err != nil || submitter == nil || logger == nil {
		return nil, errors.New("invalid webhook handler settings")
	}
	auth, err := newTokenAuthenticator(inboundToken)
	if err != nil {
		return nil, errors.New("invalid webhook handler settings")
	}
	handler := &WebhookHandler{
		config:    config,
		auth:      auth,
		submitter: submitter,
		logger:    logger,
		semaphore: make(chan struct{}, maxConcurrentWebhook),
		limiter:   newFixedWindowLimiter(maxRequestsPerSecond),
	}
	handler.ready.Store(true)
	return handler, nil
}

func (handler *WebhookHandler) SetReady(ready bool) {
	handler.ready.Store(ready)
}

func (handler *WebhookHandler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	request.Close = true

	switch request.URL.Path {
	case "/livez":
		handler.serveProbe(writer, request, true)
	case "/readyz":
		handler.serveProbe(writer, request, handler.ready.Load())
	case "/api/v1/alerts":
		handler.serveWebhook(writer, request)
	default:
		writeStatus(writer, http.StatusNotFound)
	}
}

func (handler *WebhookHandler) serveProbe(writer http.ResponseWriter, request *http.Request, healthy bool) {
	if request.Method != http.MethodGet {
		writer.Header().Set("Allow", http.MethodGet)
		writeStatus(writer, http.StatusMethodNotAllowed)
		return
	}
	if !healthy {
		writeStatus(writer, http.StatusServiceUnavailable)
		return
	}
	writeStatus(writer, http.StatusNoContent)
}

func (handler *WebhookHandler) serveWebhook(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writer.Header().Set("Allow", http.MethodPost)
		writeStatus(writer, http.StatusMethodNotAllowed)
		return
	}
	if !handler.authorized(request) {
		handler.log("rejected", "authentication_failed", 0, 0)
		writeStatus(writer, http.StatusUnauthorized)
		return
	}
	if !handler.limiter.Allow(time.Now()) {
		handler.log("rejected", "rate_limited", 0, 0)
		writeStatus(writer, http.StatusTooManyRequests)
		return
	}
	select {
	case handler.semaphore <- struct{}{}:
		defer func() { <-handler.semaphore }()
	default:
		handler.log("rejected", "concurrency_limited", 0, 0)
		writeStatus(writer, http.StatusServiceUnavailable)
		return
	}
	if request.ContentLength <= 0 || request.ContentLength > maxRequestBytes || len(request.TransferEncoding) != 0 {
		handler.log("rejected", "invalid_size", 0, 0)
		if request.ContentLength > maxRequestBytes {
			writeStatus(writer, http.StatusRequestEntityTooLarge)
		} else {
			writeStatus(writer, http.StatusBadRequest)
		}
		return
	}
	mediaType, parameters, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" || len(parameters) != 0 {
		handler.log("rejected", "invalid_media_type", 0, 0)
		writeStatus(writer, http.StatusUnsupportedMediaType)
		return
	}

	body := make([]byte, request.ContentLength)
	if _, err := readFullRequest(request, body); err != nil {
		handler.log("rejected", "invalid_body", 0, 0)
		writeStatus(writer, http.StatusBadRequest)
		return
	}
	var payload AlertmanagerPayload
	if err := decodeExactJSON(body, &payload); err != nil {
		handler.log("rejected", "invalid_payload", 0, 0)
		writeStatus(writer, http.StatusBadRequest)
		return
	}
	events, dropped, err := Transform(payload, handler.config)
	if err != nil {
		handler.log("rejected", "invalid_payload", 0, 0)
		writeStatus(writer, http.StatusBadRequest)
		return
	}
	for _, event := range events {
		if err := handler.submitter.Submit(request.Context(), event); err != nil {
			handler.log("error", "submission_failed", 0, dropped)
			writeStatus(writer, http.StatusBadGateway)
			return
		}
	}
	handler.log("accepted", "", len(events), dropped)
	writeStatus(writer, http.StatusAccepted)
}

func (handler *WebhookHandler) authorized(request *http.Request) bool {
	values := request.Header.Values("Authorization")
	if len(values) != 1 || !strings.HasPrefix(values[0], "Bearer ") {
		return false
	}
	token := strings.TrimPrefix(values[0], "Bearer ")
	return token != "" && handler.auth.matches(token)
}

func (handler *WebhookHandler) log(outcome, errorClass string, mapped, dropped int) {
	attributes := []any{"outcome", outcome, "mapped_count", mapped, "dropped_count", dropped}
	if errorClass != "" {
		attributes = append(attributes, "error_class", errorClass)
	}
	handler.logger.Info("webhook request completed", attributes...)
}

func writeStatus(writer http.ResponseWriter, status int) {
	writer.WriteHeader(status)
}

func readFullRequest(request *http.Request, body []byte) (int, error) {
	read, err := io.ReadFull(request.Body, body)
	if err != nil {
		return read, err
	}
	extra := make([]byte, 1)
	count, err := request.Body.Read(extra)
	if count != 0 || !errors.Is(err, io.EOF) {
		return read, errors.New("request body exceeds content length")
	}
	return read, nil
}

type fixedWindowLimiter struct {
	mu       sync.Mutex
	window   time.Time
	count    int
	capacity int
}

func newFixedWindowLimiter(capacity int) *fixedWindowLimiter {
	return &fixedWindowLimiter{capacity: capacity}
}

func (limiter *fixedWindowLimiter) Allow(now time.Time) bool {
	limiter.mu.Lock()
	defer limiter.mu.Unlock()
	window := now.Truncate(time.Second)
	if window != limiter.window {
		limiter.window = window
		limiter.count = 0
	}
	if limiter.count >= limiter.capacity {
		return false
	}
	limiter.count++
	return true
}

type LimitedListener struct {
	net.Listener
	semaphore chan struct{}
}

func NewLimitedTLSListener(port int, certificate tls.Certificate) (net.Listener, error) {
	if port < 1 || port > 65535 || len(certificate.Certificate) == 0 {
		return nil, errors.New("invalid listener settings")
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort("0.0.0.0", strconv.Itoa(port)))
	if err != nil {
		return nil, fmt.Errorf("listener unavailable: %w", err)
	}
	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{certificate},
		MinVersion:   tls.VersionTLS12,
		NextProtos:   []string{"http/1.1"},
	}
	return tls.NewListener(&LimitedListener{Listener: listener, semaphore: make(chan struct{}, maxConnections)}, tlsConfig), nil
}

func (listener *LimitedListener) Accept() (net.Conn, error) {
	for {
		connection, err := listener.Listener.Accept()
		if err != nil {
			return nil, err
		}
		select {
		case listener.semaphore <- struct{}{}:
			return &limitedConnection{Conn: connection, release: func() { <-listener.semaphore }}, nil
		default:
			_ = connection.Close()
		}
	}
}

type limitedConnection struct {
	net.Conn
	once    sync.Once
	release func()
}

func (connection *limitedConnection) Close() error {
	error := connection.Conn.Close()
	connection.once.Do(connection.release)
	return error
}

func NewHTTPServer(handler http.Handler) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       3 * time.Second,
		WriteTimeout:      6 * time.Second,
		IdleTimeout:       time.Second,
		MaxHeaderBytes:    16 * 1024,
	}
}
