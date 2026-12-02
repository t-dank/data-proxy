// Package server runs the HTTP servers and shuts them down cleanly.
package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"data-proxy/internal/config"
)

// Server is one port to listen on.
type Server struct {
	Name    string
	Addr    string
	Handler http.Handler
}

// Run serves until ctx is done or a server fails, then shuts all of them down.
func Run(ctx context.Context, tls config.TLSConfig, log *slog.Logger, list ...Server) error {
	if tls.CertFile == "" {
		log.Warn("TLS is off: API keys and the admin password travel in clear text; use server.tls or a TLS-terminating reverse proxy outside a trusted network")
	}
	servers := make([]*http.Server, len(list))
	errc := make(chan error, len(list))
	for i, s := range list {
		srv := newHTTPServer(s.Addr, s.Handler)
		servers[i] = srv
		log.Info("listening", "what", s.Name, "addr", s.Addr, "tls", tls.CertFile != "")
		go func() {
			if tls.CertFile != "" {
				errc <- srv.ListenAndServeTLS(tls.CertFile, tls.KeyFile)
			} else {
				errc <- srv.ListenAndServe()
			}
		}()
	}

	var runErr error
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			runErr = err
		}
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, srv := range servers {
		_ = srv.Shutdown(shutdownCtx)
	}
	return runErr
}

func newHTTPServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
}
