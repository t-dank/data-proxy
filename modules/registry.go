// Package modules is where you plug in your own modules. Copy modules/dbinfo
// (one file) or modules/items (layers), then add it to List and Access below.
package modules

import (
	"data-proxy/internal/moduleapi"
	"data-proxy/modules/dbinfo"
	"data-proxy/modules/items"
)

// List maps a module name (also its URL: /v1/<name>) to the databases it may read.
func List() map[string]moduleapi.Entry {
	return map[string]moduleapi.Entry{
		"items":  {Module: items.New(), Databases: []string{"main"}},
		"dbinfo": {Module: dbinfo.New(), Databases: []string{"main"}},
		// "orders": {Module: orders.New(), Databases: []string{"main"}},
	}
}

// Access maps a client from config.yaml to the modules it may use.
func Access() moduleapi.Access {
	return moduleapi.Access{
		"app": {"items", "dbinfo"},
		// "mobile": {"items", "orders"},
	}
}
