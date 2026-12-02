// Package handlers has the HTTP layer: endpoint handlers and the middleware in front of them.
package handlers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"golang.org/x/time/rate"

	"data-proxy/internal/moduleapi"
	"data-proxy/internal/netutil"
	"data-proxy/internal/services"
)

// RequireKey checks the Bearer key, that the client may use module ("" = any)
// and its rate limit, then puts the client in the request context.
func RequireKey(a *services.Auth, log *slog.Logger, module string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := netutil.RemoteIP(r)
			key, hasBearer := strings.CutPrefix(strings.TrimSpace(r.Header.Get("Authorization")), "Bearer ")
			if !hasBearer {
				key = ""
			}
			c, keyID, err := a.Authenticate(key, ip)
			if err != nil {
				deny(w, r, log, ip, "", err)
				return
			}
			setLogInfo(r, c.Name(), keyID)
			if err := a.Authorize(c, module); err != nil {
				deny(w, r, log, ip, c.Name(), err)
				return
			}
			ctx := services.WithClient(r.Context(), c)
			ctx = moduleCaller(ctx, c.Name(), keyID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// deny sends a short message; the real reason goes to the log only.
// client is "" when the key was not recognised.
func deny(w http.ResponseWriter, r *http.Request, log *slog.Logger, ip netip.Addr, client string, err error) {
	var d *services.Denied
	if !errors.As(err, &d) {
		d = &services.Denied{Status: http.StatusInternalServerError, Reason: err.Error()}
	}
	attrs := []any{"reason", d.Reason, "ip", ip.String(), "path", r.URL.Path}
	if client != "" {
		attrs = append(attrs, "client", client)
	}
	if d.Status != http.StatusTooManyRequests {
		log.Warn("request rejected", attrs...)
	}
	switch d.Status {
	case http.StatusUnauthorized:
		w.Header().Set("WWW-Authenticate", `Bearer realm="data-proxy"`)
		moduleapi.Error(w, d.Status, "unauthorized")
	case http.StatusTooManyRequests:
		w.Header().Set("Retry-After", "1")
		moduleapi.Error(w, d.Status, "rate limit exceeded")
	default:
		moduleapi.Error(w, d.Status, "forbidden")
	}
}

// AdminLogin checks the allowed IPs and the admin login (HTTP Basic).
func AdminLogin(pw *services.Password, ips netutil.AllowList, log *slog.Logger) func(http.Handler) http.Handler {
	if !pw.Configured() {
		log.Warn("no admin password yet: run `data-proxy reset-admin` to set one (no restart needed)")
	}
	// Slows down password guessing: 5 attempts per second for everyone together.
	failures := rate.NewLimiter(5, 10)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := netutil.RemoteIP(r)
			if !ips.Allows(ip) {
				log.Warn("admin request from a disallowed IP", "ip", ip.String())
				moduleapi.Error(w, http.StatusForbidden, "forbidden")
				return
			}
			user, pass, _ := r.BasicAuth()
			ok, err := pw.Check(user, pass)
			if err != nil {
				log.Error("admin login impossible", "err", err.Error())
			}
			if !ok {
				if !failures.Allow() {
					moduleapi.Error(w, http.StatusTooManyRequests, "too many attempts")
					return
				}
				log.Warn("admin login failed", "ip", ip.String())
				w.Header().Set("WWW-Authenticate", `Basic realm="data-proxy admin", charset="UTF-8"`)
				moduleapi.Error(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func moduleCaller(ctx context.Context, client, keyID string) context.Context {
	return moduleapi.WithCaller(ctx, moduleapi.Caller{Client: client, KeyID: keyID})
}

func Timeout(d time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func NoCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func PageHeaders(next http.Handler) http.Handler {
	return NoCache(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		next.ServeHTTP(w, r)
	}))
}

// SameOrigin blocks CSRF: browsers resend the admin password, so a malicious
// page could make the admin's browser create or revoke keys. Cross-site pages
// cannot send a custom header without CORS, and we allow none.
func SameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Requested-By") != "data-proxy" {
			moduleapi.Error(w, http.StatusForbidden, "missing header X-Requested-By: data-proxy")
			return
		}
		if o := r.Header.Get("Origin"); o != "" {
			u, err := url.Parse(o)
			if err != nil || u.Host != r.Host {
				moduleapi.Error(w, http.StatusForbidden, "cross-origin request refused")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

type logInfoKey struct{}

type logInfo struct{ client, keyID string }

func setLogInfo(r *http.Request, client, keyID string) {
	if info, _ := r.Context().Value(logInfoKey{}).(*logInfo); info != nil {
		info.client, info.keyID = client, keyID
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) { w.status = code; w.ResponseWriter.WriteHeader(code) }

// LogRequests writes one audit line per request. Keys are never logged.
func LogRequests(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			info := &logInfo{}
			sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(sw, r.WithContext(context.WithValue(r.Context(), logInfoKey{}, info)))
			log.Info("request", "client", info.client, "key_id", info.keyID, "ip", netutil.RemoteIP(r).String(),
				"method", r.Method, "path", r.URL.Path, "status", sw.status, "ms", time.Since(start).Milliseconds())
		})
	}
}
