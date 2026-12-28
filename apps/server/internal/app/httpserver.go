package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/config"
)

type httpServer struct {
	cfg      config.Config
	handler  http.Handler
	logger   *slog.Logger
	listener net.Listener
	server   *http.Server
	ready    *atomic.Bool
}

func newHTTPServer(cfg config.Config, handler http.Handler, logger *slog.Logger, ready *atomic.Bool) *httpServer {
	return &httpServer{cfg: cfg, handler: handler, logger: logger, ready: ready}
}

func (s *httpServer) Start() error {
	address := net.JoinHostPort(s.cfg.Host, fmt.Sprintf("%d", s.cfg.Port))
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen %s: %w", address, err)
	}
	s.listener = listener
	server := &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          nil,
	}
	s.server = server
	if s.cfg.HTTPS.CertPath != "" && s.cfg.HTTPS.KeyPath != "" {
		go func() {
			if err := server.ServeTLS(listener, s.cfg.HTTPS.CertPath, s.cfg.HTTPS.KeyPath); err != nil && !errors.Is(err, http.ErrServerClosed) {
				if s.logger != nil {
					s.logger.Error("https server stopped with error", "error", err.Error())
				}
			}
		}()
	} else {
		go func() {
			if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
				if s.logger != nil {
					s.logger.Error("http server stopped with error", "error", err.Error())
				}
			}
		}()
	}
	if s.ready != nil {
		s.ready.Store(true)
	}
	if s.logger != nil {
		s.logger.Info("http server listening", "address", listener.Addr().String(), "tls", s.cfg.HTTPS.CertPath != "")
	}
	return nil
}

func (s *httpServer) Address() string {
	if s.listener == nil {
		return ""
	}
	return s.listener.Addr().String()
}

func (s *httpServer) Shutdown(ctx context.Context) error {
	if s.ready != nil {
		s.ready.Store(false)
	}
	if s.server == nil {
		return nil
	}
	err := s.server.Shutdown(ctx)
	if err != nil {
		_ = s.server.Close()
	}
	return err
}
