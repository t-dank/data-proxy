package services

import (
	"context"
	"maps"
	"slices"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"

	"data-proxy/internal/netutil"
)

// Client is one client from config.yaml, with its modules from the access list.
type Client struct {
	name     string
	modules  map[string]bool
	ips      netutil.AllowList
	expires  *time.Time
	disabled bool
	limiter  *rate.Limiter

	lastSeen atomic.Int64 // unix nanoseconds of the last accepted request
	requests atomic.Int64 // accepted requests
	denied   atomic.Int64 // requests to a module the client may not use
}

func (c *Client) Name() string { return c.name }

func (c *Client) CanUse(module string) bool { return c.modules[module] }

func (c *Client) Modules() []string { return slices.Sorted(maps.Keys(c.modules)) }

func (c *Client) Usage() (requests, denied int64, lastSeen *time.Time) {
	if ns := c.lastSeen.Load(); ns != 0 {
		t := time.Unix(0, ns)
		lastSeen = &t
	}
	return c.requests.Load(), c.denied.Load(), lastSeen
}

type clientKey struct{}

func WithClient(ctx context.Context, c *Client) context.Context {
	return context.WithValue(ctx, clientKey{}, c)
}

// ClientFrom returns the authenticated client, or nil.
func ClientFrom(ctx context.Context) *Client {
	c, _ := ctx.Value(clientKey{}).(*Client)
	return c
}
