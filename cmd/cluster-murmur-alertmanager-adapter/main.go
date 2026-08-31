package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/neodymium6/cluster-murmur-alertmanager-adapter/internal/adapter"
)

var version = "development"

type serveOptions struct {
	configFile       string
	listenPort       int
	tlsCertificate   string
	tlsKey           string
	inboundTokenFile string
	murmurPort       int
	murmurTokenFile  string
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "cluster-murmur-alertmanager-adapter: operation failed")
		os.Exit(1)
	}
}

func run(arguments []string) error {
	if len(arguments) == 1 && arguments[0] == "--version" {
		fmt.Println(version)
		return nil
	}
	if len(arguments) == 0 || arguments[0] != "serve" {
		return errors.New("expected serve command")
	}
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	options := serveOptions{}
	flags.StringVar(&options.configFile, "config", "", "path to adapter configuration")
	flags.IntVar(&options.listenPort, "listen-port", 18443, "HTTPS listener port")
	flags.StringVar(&options.tlsCertificate, "tls-cert-file", "", "path to the TLS certificate")
	flags.StringVar(&options.tlsKey, "tls-key-file", "", "path to the TLS private key")
	flags.StringVar(&options.inboundTokenFile, "inbound-token-file", "", "path to the inbound Bearer token")
	flags.IntVar(&options.murmurPort, "murmur-port", 18081, "Cluster Murmur loopback ingestion port")
	flags.StringVar(&options.murmurTokenFile, "murmur-token-file", "", "path to the Cluster Murmur ingestion token")
	if err := flags.Parse(arguments[1:]); err != nil || flags.NArg() != 0 {
		return errors.New("invalid command options")
	}
	return serve(options)
}

func serve(options serveOptions) error {
	config, err := adapter.LoadConfig(options.configFile)
	if err != nil {
		return err
	}
	inboundToken, err := adapter.ReadToken(options.inboundTokenFile)
	if err != nil {
		return err
	}
	murmurToken, err := adapter.ReadToken(options.murmurTokenFile)
	if err != nil {
		return err
	}
	certificate, err := tls.LoadX509KeyPair(options.tlsCertificate, options.tlsKey)
	if err != nil {
		return errors.New("invalid TLS key pair")
	}
	client, err := adapter.NewMurmurClient(options.murmurPort, murmurToken)
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	handler, err := adapter.NewWebhookHandler(config, inboundToken, client, logger)
	if err != nil {
		return err
	}
	listener, err := adapter.NewLimitedTLSListener(options.listenPort, certificate)
	if err != nil {
		return err
	}
	server := adapter.NewHTTPServer(handler)
	stopContext, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	serveErrors := make(chan error, 1)
	go func() {
		serveErrors <- server.Serve(listener)
	}()
	logger.Info("adapter started")
	select {
	case err := <-serveErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return errors.New("HTTPS server failed")
	case <-stopContext.Done():
		handler.SetReady(false)
		shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownContext); err != nil {
			return errors.New("HTTPS server shutdown failed")
		}
		logger.Info("adapter stopped")
		return nil
	}
}
