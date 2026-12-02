// Package services has the logic: API keys and access (auth), key management,
// the admin login (password) and the status report.
package services

import (
	"crypto/sha256"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"golang.org/x/time/rate"

	"data-proxy/internal/config"
	"data-proxy/internal/moduleapi"
	"data-proxy/internal/netutil"
	"data-proxy/internal/repositories"
)

// Denied is why a request was refused. Reason goes to the log only, never to the caller.
type Denied struct {
	Status int
	Reason string
}

func (d *Denied) Error() string { return d.Reason }

type Auth struct {
	clients []*Client
	byName  map[string]*Client
	keys    *repositories.KeyStore // keys created on the status page
	log     *slog.Logger
	now     func() time.Time
}

// New joins the clients in config.yaml with the access list. Any mismatch is
// an error, so a typo stops startup instead of changing access by accident.
func NewAuth(cfg *config.Config, modules []string, access moduleapi.Access, keys *repositories.KeyStore, log *slog.Logger) (*Auth, error) {
	s := &Auth{log: log, now: time.Now, keys: keys, byName: map[string]*Client{}}
	exists := map[string]bool{}
	for _, m := range modules {
		exists[m] = true
	}
	for _, name := range slices.Sorted(maps.Keys(access)) {
		if _, ok := cfg.Clients[name]; !ok {
			return nil, fmt.Errorf("access list in code names client %q, but config.yaml has no such client", name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(cfg.Clients)) {
		cc := cfg.Clients[name]
		c := &Client{name: name, modules: map[string]bool{}, expires: cc.Expires, disabled: cc.Disabled}
		if len(access[name]) == 0 {
			return nil, fmt.Errorf("client %s is in config.yaml but has no modules in the access list (modules/registry.go)", name)
		}
		for _, m := range access[name] {
			if !exists[m] {
				return nil, fmt.Errorf("access list: client %s: module %q does not exist (available: %s)", name, m, strings.Join(modules, ", "))
			}
			c.modules[m] = true
		}
		ips, err := netutil.ParseAllowList(cc.AllowIPs)
		if err != nil {
			return nil, fmt.Errorf("client %s: bad allow_ips: %w", name, err)
		}
		c.ips = ips
		rl := config.DefaultRateLimit
		if cc.RateLimit != nil {
			rl = *cc.RateLimit
		}
		if rl.PerSecond > 0 {
			c.limiter = rate.NewLimiter(rate.Limit(rl.PerSecond), max(rl.Burst, 1))
		}
		s.byName[name] = c
	}
	return s, nil
}

func (s *Auth) Client(name string) *Client { return s.byName[name] }

// Authenticate finds the client that owns key and checks its limits.
func (s *Auth) Authenticate(key string, ip netip.Addr) (*Client, string, error) {
	key = strings.Trim(strings.TrimSpace(key), `"'`) // forgive stray spaces or quotes from copy-paste
	if key == "" {
		return nil, "", &Denied{http.StatusUnauthorized, "missing API key"}
	}
	var found *Client
	var keyID string
	if k := s.keys.Lookup(sha256.Sum256([]byte(key))); k != nil {
		found = s.byName[k.Client] // nil if the client was removed from config.yaml
		keyID = k.ID
		if found != nil {
			k.Touch(s.now())
		}
	}
	switch {
	case found == nil:
		// Never log the key; its shape is enough to spot copy-paste mistakes.
		return nil, "", &Denied{http.StatusUnauthorized, fmt.Sprintf("unknown API key (%d characters, starts with %q; a full key has %d and starts with %q)",
			len(key), key[:min(3, len(key))], len(KeyPrefix)+43, KeyPrefix)}
	case found.disabled:
		return nil, "", &Denied{http.StatusUnauthorized, "client " + found.name + " is disabled"}
	case found.expires != nil && s.now().After(*found.expires):
		return nil, "", &Denied{http.StatusUnauthorized, "client " + found.name + " key expired"}
	case !found.ips.Allows(ip):
		return nil, "", &Denied{http.StatusForbidden, "client " + found.name + " not allowed from this IP"}
	}
	return found, keyID, nil
}

// Authorize checks that c may use module ("" = any) and its rate limit.
func (s *Auth) Authorize(c *Client, module string) error {
	if module != "" && !c.CanUse(module) {
		c.denied.Add(1)
		return &Denied{http.StatusForbidden, "module " + module + " not allowed"}
	}
	if c.limiter != nil && !c.limiter.Allow() {
		return &Denied{http.StatusTooManyRequests, "rate limit exceeded"}
	}
	c.requests.Add(1)
	c.lastSeen.Store(s.now().UnixNano())
	return nil
}
