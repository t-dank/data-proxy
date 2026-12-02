# data-proxy

A safe, read-only, modular HTTP proxy between services and databases.
Services (clients) call it with an API key instead of connecting to databases directly.
Each kind of data is served by a module.

It ships with two example modules to copy when you write your own:
`dbinfo` (one file) and `items` (handler, service and repository layers).

```
your app ──(API key)──► core ──► items module ──► PostgreSQL (read-only)
```

- **core** checks the API key and that the client may use the module, then passes the request on.
- **module**: one kind of data. Each module is a folder in `modules/`.

## Project layout

```
cmd/data-proxy/       entry point: serve, access, reset-admin
internal/
  app/                wires everything together
  config/             reads and checks config.yaml
  router/             maps URLs to handlers, adds middleware
  server/             runs the HTTP servers, graceful shutdown
  handlers/           HTTP: api.go, admin.go (endpoints), middleware.go (checks before them)
  services/           logic: auth.go (keys, access), keys.go, password.go, status.go
  repositories/       files on disk: keys.go (keys.json), admin.go (admin.json)
  models/             entities shared by the layers: Key, AdminLogin, StatusReport
  database/           read-only PostgreSQL connections
  moduleapi/          what a module plugs into: interface, Deps, Router, JSON/error helpers
  netutil/            client IPs and IP allow lists
modules/              your modules + registry.go (the list of modules and access)
frontend/             status page (HTML, CSS, JS), built into the binary
deploy/  docs/
```

A request goes: client -> router -> handlers -> services -> repositories / modules -> database.
The layers pass entities from `models/` between them.

## Where things are decided

| Question | Answer is in |
|---|---|
| Which modules exist, and which databases each may read | `modules/registry.go` (code) |
| Which client may use which modules | `modules/registry.go` (code) |
| Each client's API key and limits | `clients:` in `config.yaml` |
| Where the databases are | `databases:` in `config.yaml` |

`modules/registry.go` holds both lists:

```go
func List() map[string]moduleapi.Entry {
	return map[string]moduleapi.Entry{
		"items":  {Module: items.New(), Databases: []string{"main"}},
		"dbinfo": {Module: dbinfo.New(), Databases: []string{"main"}},
	}
}

func Access() moduleapi.Access {
	return moduleapi.Access{
		"app": {"items", "dbinfo"},   // client -> modules it may use
	}
}
```

The module name (`"items"`) is also its URL: `/v1/items/...`.
A module gets only the databases listed next to it, and cannot open any other.
The client name (`"app"`) must match a client in `config.yaml`, where its key is.

To see who can use what:

```
$ ./bin/data-proxy access -config config.yaml
CLIENT   MODULES         LIMITS
app      items, dbinfo   -

MODULE   DATABASES   USED BY   STATUS
dbinfo   main        app       ok
items    main        app       ok
```

The same access lines are written to the log every time the proxy starts.

## Status page

A page that shows whether each database is connected, which modules work, and
which clients call them. It runs on its own port, set in `config.yaml`:

```yaml
admin:
  listen: "0.0.0.0:9090"
  # state_dir: /var/lib/data-proxy   # default: keys and the admin password hash are saved here
```

Open `http://<server>:9090` and log in with the login from `reset-admin` (below). The page refreshes every
5 seconds. It never shows database passwords or client keys.

### Admin login

Set it (and reset it if you lose it) with:

```bash
sudo ./bin/data-proxy reset-admin -config /etc/data-proxy/config.yaml               # new password
sudo ./bin/data-proxy reset-admin -config /etc/data-proxy/config.yaml -user timofey # new login + password
```

It prints the login and a new password. The first login is `admin`; without `-user` the
current login is kept. It works at once, with no restart, and client keys stay the same.
Only the password hash is saved, in `<state_dir>/admin.json`. Until you run it, nobody can log in.

## Client keys (no restart)

Each client needs an API key. Keys are created only here, while the proxy runs:

- **On the status page:** open a client, click **+ New key**, copy the key (shown once), give it to the app.
  **Revoke** stops a key immediately.
- **With the admin API** (admin port, admin password):

```bash
# create a key for app
curl -u admin:$ADMIN_PASSWORD -H "X-Requested-By: data-proxy" \
     -H "Content-Type: application/json" -d '{"label":"production"}' \
     -X POST http://<server>:9090/api/clients/app/keys
# -> {"id":"k_1a2b3c4d","key":"dp_...","note":"Shown once..."}

# list app's keys (never shows the keys themselves)
curl -u admin:$ADMIN_PASSWORD http://<server>:9090/api/clients/app/keys

# revoke one
curl -u admin:$ADMIN_PASSWORD -H "X-Requested-By: data-proxy" \
     -X DELETE http://<server>:9090/api/clients/app/keys/k_1a2b3c4d
```

Safety:
- These endpoints exist only on the admin port, behind the admin password (wrong passwords are rate limited).
- `X-Requested-By: data-proxy` is required, and requests from other web sites are refused, so a malicious page
  cannot use the admin's logged-in browser.
- Only key hashes are saved, in `<admin.state_dir>/keys.json` (mode 0600). A key is shown once, at creation.
- Every create and revoke is logged with the admin's IP. Optional `admin.allow_ips` limits who can reach the port.
- The client must already be in `config.yaml` (with its limits) and in `Access()` in `modules/registry.go`.

Keys and the admin login are saved in `admin.state_dir`, by default `/var/lib/data-proxy`.
In Docker, mount a volume there and don't change it. For systemd, `StateDirectory=data-proxy`
in `deploy/data-proxy.service` creates that folder for the service.

## Run

```bash
go build -o bin/data-proxy ./cmd/data-proxy
cp config.example.yaml config.yaml   # set your databases and clients
                                     # (locally, set admin.state_dir: ./state)
export DB_USER=... DB_PASSWORD=... DB_HOST=... DB_NAME=...
./bin/data-proxy -config config.yaml               # first start creates state_dir
./bin/data-proxy reset-admin -config config.yaml   # prints the admin password
# open the status page, pick a client, click "+ New key", give the key to the app
```

## Adding a module (e.g. `orders`)

1. For a small module, copy `modules/dbinfo`: everything in one file.
   For a bigger one, copy `modules/items` to `modules/orders`. It has three layers:
   - `handler.go`: HTTP, reads the request and writes the answer
   - `service.go`: rules, checks input and calls the repository
   - `repository.go`: SQL, the only place that talks to the database

   and `module.go`, which plugs them into the proxy:
   ```go
   func New() *Module                              // called from registry.go
   func (m *Module) Init(deps moduleapi.Deps) error   // get its database: deps.DB()
   func (m *Module) Routes(r moduleapi.Router)        // r.Handle("GET", "/{id}", h.get)
   ```
   Optional: `Validate` (check SQL at startup), `Health`, `Close`.
2. Add one line to `List()` in `modules/registry.go`: `"orders": {Module: orders.New(), Databases: []string{"main"}},`
3. In the same file, add `"orders"` to `Access()` for each client that needs it.

## Security

| What | How |
|---|---|
| Who can call | Each client has its own API key: `Authorization: Bearer dp_...` |
| Keys stored safely | Only a SHA-256 hash of each key is saved (`keys.json`, mode 0600) |
| What each client can do | Its entry in `Access()`; anything else gets 403 |
| Extra limits per client | `allow_ips`, `expires`, `disabled`, `rate_limit` |
| No writes | Every database session is read-only |
| Fails closed | No clients, a client without access, or access to a module that doesn't exist = the service refuses to start |
| Database isolation | A module gets only the databases listed for it in `registry.go` |
| One bad module | Missing database, failed start or bad SQL switches off only that module (503); the rest keep working |
| Audit | One log line per request with client name, IP and result; keys are never logged |
| Errors | Callers get short messages; details only go to the log |

Revoke a key: click **Revoke** on the status page (works at once).
Block a whole client: set `disabled: true` (or delete it) and restart.
Rotate a key: create a new one, give it to the app, then revoke the old one.
Turn on TLS (`server.tls`) unless the network between your apps and the proxy is trusted.

## API

| Method | Path | |
|---|---|---|
| GET | `/healthz` | public, `{"status":"ok"}` or `{"status":"degraded"}` (always 200) |
| GET | `/v1/ping` | connection test: needs a valid key, touches no database. `{"status":"ok","client","key_id","time"}` |
| GET | `/v1/modules` | modules the calling client may use, and which are switched off |
| GET | `/v1/dbinfo` | example module: `{"version"}` |
| GET | `/v1/items/{id}` | example module: `{"id","name"}` |

Status codes: 400 bad input, 401 bad/missing key, 403 not allowed, 404 not found,
429 rate limit, 500 query failed, 503 database unreachable.

## Test

```bash
go test ./...
```
