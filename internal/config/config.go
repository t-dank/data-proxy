// Package config reads and checks config.yaml.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"data-proxy/internal/netutil"
)

type Config struct {
	Server    ServerConfig              `yaml:"server"`
	Admin     AdminConfig               `yaml:"admin"`
	Databases map[string]DatabaseConfig `yaml:"databases"`
	Clients   map[string]ClientConfig   `yaml:"clients"`
}

type ServerConfig struct {
	Listen       string        `yaml:"listen"`
	QueryTimeout time.Duration `yaml:"query_timeout"`
	TLS          TLSConfig     `yaml:"tls"`
}

type TLSConfig struct {
	CertFile string `yaml:"cert_file"`
	KeyFile  string `yaml:"key_file"`
}

// AdminConfig is the status page, where client keys are created.
type AdminConfig struct {
	// Listen is a separate port from the API.
	Listen string `yaml:"listen"`
	// StateDir holds the key hashes and the admin password hash.
	// Default: DefaultStateDir.
	StateDir string `yaml:"state_dir"`
	// AllowIPs limits who can open the status page.
	AllowIPs []string `yaml:"allow_ips"`
}

type DatabaseConfig struct {
	// URL may use ${VAR}, so passwords stay out of the file.
	URL      string `yaml:"url"`
	MaxConns int32  `yaml:"max_conns"`
}

// ClientConfig is one app allowed to call the proxy. Its keys are created on the status page.
type ClientConfig struct {
	AllowIPs []string   `yaml:"allow_ips"`
	Expires  *time.Time `yaml:"expires"`
	Disabled bool       `yaml:"disabled"`
	// nil means DefaultRateLimit.
	RateLimit *RateLimit `yaml:"rate_limit"`
}

type RateLimit struct {
	PerSecond float64 `yaml:"per_second"`
	Burst     int     `yaml:"burst"`
}

var DefaultRateLimit = RateLimit{PerSecond: 20, Burst: 40}

// DefaultStateDir is where keys and the admin login are saved unless
// admin.state_dir says otherwise. The Docker image uses this path.
const DefaultStateDir = "/var/lib/data-proxy"

func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c, err := Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// Parse fails on unknown fields, so typos are caught at startup.
func Parse(raw []byte) (*Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return nil, err
	}
	c.setDefaults()
	return &c, c.validate()
}

func (c *Config) setDefaults() {
	if c.Admin.StateDir == "" {
		c.Admin.StateDir = DefaultStateDir
	}
	if c.Server.Listen == "" {
		c.Server.Listen = ":8080"
	}
	if c.Server.QueryTimeout == 0 {
		c.Server.QueryTimeout = 3 * time.Second
	}
	for name, db := range c.Databases {
		db.URL = os.ExpandEnv(db.URL)
		if db.MaxConns == 0 {
			db.MaxConns = 5
		}
		c.Databases[name] = db
	}
}

func (c *Config) validate() error {
	var errs []error
	if (c.Server.TLS.CertFile == "") != (c.Server.TLS.KeyFile == "") {
		errs = append(errs, errors.New("server.tls needs both cert_file and key_file"))
	}
	if c.Admin.Listen == "" {
		errs = append(errs, errors.New("admin.listen is required: client keys are created on the status page"))
	}
	if _, err := netutil.ParseAllowList(c.Admin.AllowIPs); err != nil {
		errs = append(errs, fmt.Errorf("admin.allow_ips: %w", err))
	}
	if len(c.Clients) == 0 {
		errs = append(errs, errors.New("no clients configured: add one under clients:"))
	}
	return errors.Join(errs...)
}

// CheckDatabases reports the first name that is not under `databases:`.
func (c *Config) CheckDatabases(names []string) error {
	for _, db := range names {
		if _, ok := c.Databases[db]; !ok {
			return fmt.Errorf("database %q is not in config.yaml (available: %s)", db, strings.Join(slices.Sorted(maps.Keys(c.Databases)), ", "))
		}
	}
	return nil
}

// Limits describes a client's limits in one line, e.g. "expires 2027-12-31".
func (cc ClientConfig) Limits() string {
	var l []string
	if cc.Disabled {
		l = append(l, "DISABLED")
	}
	if cc.Expires != nil {
		l = append(l, "expires "+cc.Expires.Format("2006-01-02"))
	}
	if len(cc.AllowIPs) > 0 {
		l = append(l, "only from "+strings.Join(cc.AllowIPs, ", "))
	}
	if cc.RateLimit != nil {
		l = append(l, fmt.Sprintf("%g req/s", cc.RateLimit.PerSecond))
	}
	if len(l) == 0 {
		return "-"
	}
	return strings.Join(l, "; ")
}
