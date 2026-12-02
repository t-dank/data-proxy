# data-proxy

A small read-only HTTP service that sits between your apps and your databases.
Apps call it with an API key and get only the data you decided to expose.

```
app ──(API key)──► data-proxy ──(read-only)──► PostgreSQL
```

## Why

I needed to give a service some data from a database without giving it access
to the database itself. data-proxy keeps the database closed: each app gets its
own key and only the endpoints written for it, nothing else.

Unlike PostgREST or Hasura, it needs no changes in the database (no views,
roles or policies). The only thing it needs there is a read-only user.

## Quick start

```bash
docker compose up --build                                       # proxy + demo database
docker compose exec app /data-proxy reset-admin -user admin     # prints the admin password
```

1. Open http://localhost:9090 and log in.
2. Click the client `app`, then **+ New key**, and copy the key.
3. Call the API:

```bash
curl -H "Authorization: Bearer <key>" localhost:8080/v1/items/1
# {"id":1,"name":"First"}
```

## How it works

- **Ports:** `8080` is the API for apps; `9090` is the status page for you.
- **Request:** the proxy checks the key, checks that this client may use this
  module, then the module runs its SQL on a read-only connection.
- **Modules:** a module is a group of endpoints that return data from a database,
  like `/v1/items/...`. In `modules/registry.go`, each module is connected to the
  database its data comes from, and it can't connect to any other.
- **Config:** `config.yaml` says which databases and clients exist.
  Passwords come from environment variables, never from the file.

## Writing a module

1. Copy `modules/dbinfo` (one file) or `modules/items` (handler, service and
   repository in separate files).
2. Add it to `List()` in `modules/registry.go` with its database.
3. Add it to `Access()` for each client that may use it.

## Security

- Every database session is read-only.
- Only SHA-256 hashes of keys are stored. A key is shown once, when created.
- Each client has its own keys, module list and rate limit, and optionally
  an IP allow list and an expiry date.
- Keys are created and revoked on the status page, with no restart.
- Wrong config stops the start instead of opening access by mistake.
- A broken module is switched off; the others keep working.

**Limits:**
- **Run one data-proxy only.** Each running data-proxy (process or container)
  keeps its own list of client keys. If you run two, a key created on one would
  not work on the other, so two data-proxies behind a load balancer are not
  supported yet.
- **PostgreSQL only.** Modules can return data only from PostgreSQL databases.

## Commands

```bash
data-proxy                  # run the proxy
data-proxy access           # show which client may use which module
data-proxy reset-admin      # set a new admin password (-user NAME to change the login)
data-proxy help
```

All of them read `/etc/data-proxy/config.yaml` by default; use `-config FILE` to change it.

## Project layout

```
cmd/data-proxy/   entry point
internal/         app, config, router, server, handlers, services, repositories, models
modules/          your modules and registry.go
frontend/         status page, built into the binary
deploy/           docker-compose demo files, systemd unit
```

## Development

```bash
go test ./...
```

## License MIT
