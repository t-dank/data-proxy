"use strict";

const REFRESH_MS = 5000;
let lastCheck = null;

/* ---------- small DOM helpers ---------- */

function el(tag, attrs = {}, ...children) {
  const n = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k === "class") n.className = v;
    else n.setAttribute(k, v);
  }
  for (const c of children) {
    if (c == null || c === false) continue;
    n.append(c instanceof Node ? c : document.createTextNode(String(c)));
  }
  return n;
}
const $ = id => document.getElementById(id);
const dot = (kind, ring) => el("span", { class: "dot " + kind + (ring ? " ring" : ""), "aria-hidden": "true" });
const pill = (kind, text) => el("span", { class: "pill pill-" + kind }, text);

function chips(items, empty) {
  if (!items || items.length === 0) return el("span", { class: "none" }, empty);
  return el("div", { class: "chips" }, ...items.map(i => el("span", { class: "chip" }, i)));
}

function ago(iso) {
  if (!iso) return "never";
  const s = Math.max(0, Math.round((Date.now() - new Date(iso).getTime()) / 1000));
  if (s < 5) return "just now";
  if (s < 60) return s + "s ago";
  const m = Math.round(s / 60);
  if (m < 60) return m + " min ago";
  const h = Math.round(m / 60);
  if (h < 48) return h + " h ago";
  return Math.round(h / 24) + " days ago";
}

/* ---------- toasts (instead of browser pop-ups) ---------- */

function toast(text, kind = "") {
  const t = el("div", { class: "toast " + kind, role: "status" }, text);
  $("toasts").append(t);
  setTimeout(() => { t.classList.add("leave"); setTimeout(() => t.remove(), 250); }, 3200);
}

/* ---------- admin API ---------- */

async function adminCall(method, path, body) {
  const r = await fetch(path, {
    method,
    credentials: "same-origin",
    headers: { "X-Requested-By": "data-proxy", ...(body ? { "Content-Type": "application/json" } : {}) },
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = r.status === 204 ? null : await r.json().catch(() => null);
  if (!r.ok) throw new Error((data && data.error) || "HTTP " + r.status);
  return data;
}

/* ---------- dialogs ---------- */

for (const d of document.querySelectorAll("dialog")) {
  d.addEventListener("click", e => { if (e.target === d) d.close(); }); // click outside the box
  for (const b of d.querySelectorAll("[data-close]")) b.addEventListener("click", () => d.close());
}

// New key: ask for a label.
let newFor = null;
function openNewKey(client) {
  newFor = client;
  $("new-client").textContent = client;
  $("new-label").value = "";
  $("new-error").hidden = true;
  $("new-submit").disabled = false;
  $("dlg-new").showModal();
  $("new-label").focus();
}
$("form-new").addEventListener("submit", async e => {
  e.preventDefault();
  const btn = $("new-submit");
  btn.disabled = true;
  try {
    const res = await adminCall("POST", `api/clients/${encodeURIComponent(newFor)}/keys`, { label: $("new-label").value.trim() });
    $("dlg-new").close();
    openClients.add(newFor);
    showKey(newFor, res.key);
    refresh();
  } catch (err) {
    $("new-error").textContent = "Could not create the key: " + err.message;
    $("new-error").hidden = false;
    btn.disabled = false;
  }
});

// Show the new key once, with a single button that copies it.
let shownKey = null;
let copyState = "copy"; // copy -> (copied | manual) -> close
function showKey(client, key) {
  shownKey = key;
  copyState = "copy";
  $("key-client").textContent = client;
  $("key-value").textContent = key;
  $("key-hint").hidden = true;
  const b = $("key-copy");
  b.textContent = "Copy key";
  b.classList.remove("is-done");
  $("dlg-key").showModal();
  b.focus();
}
$("dlg-key").addEventListener("close", () => { shownKey = null; $("key-value").textContent = ""; });

// Works on http:// too: the Clipboard API needs https, so fall back to a
// hidden text field + execCommand("copy").
async function copyText(text, host) {
  if (navigator.clipboard && window.isSecureContext) {
    try { await navigator.clipboard.writeText(text); return true; } catch { /* fall back */ }
  }
  const ta = el("textarea", { class: "offscreen", readonly: "" });
  ta.value = text;
  host.append(ta); // inside the open dialog, so it can take focus
  ta.select();
  ta.setSelectionRange(0, text.length);
  let ok = false;
  try { ok = document.execCommand("copy"); } catch { ok = false; }
  ta.remove();
  return ok;
}

$("key-copy").addEventListener("click", async () => {
  const b = $("key-copy");
  if (copyState !== "copy") { $("dlg-key").close(); return; }
  if (await copyText(shownKey, $("dlg-key"))) {
    copyState = "copied";
    b.textContent = "Copied ✓";
    b.classList.add("is-done");
    toast("Key copied to the clipboard");
    setTimeout(() => { if (copyState === "copied") $("dlg-key").close(); }, 1100);
  } else {
    copyState = "manual";
    const range = document.createRange();
    range.selectNodeContents($("key-value"));
    const sel = getSelection(); sel.removeAllRanges(); sel.addRange(range);
    $("key-hint").hidden = false;
    b.textContent = "Done";
  }
});

// Revoke.
let revoking = null;
function openRevoke(client, k) {
  revoking = { client, k };
  $("revoke-name").textContent = k.label ? `“${k.label}” (${k.id})` : k.id;
  $("revoke-client").textContent = client;
  $("revoke-error").hidden = true;
  $("revoke-confirm").disabled = false;
  $("dlg-revoke").showModal();
}
$("revoke-confirm").addEventListener("click", async () => {
  const { client, k } = revoking;
  $("revoke-confirm").disabled = true;
  try {
    await adminCall("DELETE", `api/clients/${encodeURIComponent(client)}/keys/${encodeURIComponent(k.id)}`);
    $("dlg-revoke").close();
    toast(`Key ${k.label || k.id} revoked`);
    refresh();
  } catch (err) {
    $("revoke-error").textContent = "Could not revoke the key: " + err.message;
    $("revoke-error").hidden = false;
    $("revoke-confirm").disabled = false;
  }
});

/* ---------- rendering ---------- */

// Clients whose panel is open, kept across refreshes. page#app opens app.
const openClients = new Set(location.hash.length > 1 ? [decodeURIComponent(location.hash.slice(1))] : []);

function moduleState(m) {
  if (!m) return ["bad", "Missing"];
  if (m.status === "ok") return ["ok", "Working"];
  if (m.status === "db_down") return ["warn", "Database down"];
  return ["bad", "Switched off"];
}

function renderTiles(s) {
  const active = s.clients.filter(c => c.status === "active").length;
  $("t-clients").textContent = s.clients.length;
  $("t-clients-sub").textContent = `${active} active`;

  const modOk = s.modules.filter(m => m.status === "ok").length;
  $("t-modules").replaceChildren(String(modOk), el("span", { class: "of" }, ` / ${s.modules.length}`));
  const modBad = s.modules.length - modOk;
  $("t-modules-sub").className = "tile-sub" + (modBad ? " bad" : "");
  $("t-modules-sub").textContent = modBad ? `${modBad} not working` : "all working";

  const used = s.databases.filter(d => d.status !== "unused");
  const dbOk = used.filter(d => d.status === "ok").length;
  $("t-dbs").replaceChildren(String(dbOk), el("span", { class: "of" }, ` / ${used.length}`));
  $("t-dbs-sub").className = "tile-sub" + (dbOk < used.length ? " bad" : "");
  $("t-dbs-sub").textContent = dbOk < used.length ? `${used.length - dbOk} not connected` : "all connected";

  const req = s.clients.reduce((a, c) => a + c.requests, 0);
  const denied = s.clients.reduce((a, c) => a + c.denied, 0);
  $("t-req").textContent = req.toLocaleString();
  $("t-req-sub").className = "tile-sub" + (denied ? " bad" : "");
  $("t-req-sub").textContent = denied ? `${denied.toLocaleString()} refused` : "since start";
}

function moduleRow(name, m, dbByName) {
  const [kind, label] = moduleState(m);
  const routes = (m && m.routes && m.routes.length) ? m.routes : [`ANY /v1/${name}/…`];
  const dbs = (m && m.databases.length)
    ? el("div", { class: "chips" }, ...m.databases.map(d => {
        const db = dbByName[d];
        return el("span", { class: "chip", title: db ? db.target : "" }, dot(db && db.status === "ok" ? "ok" : "bad"), d);
      }))
    : el("span", { class: "none" }, "no database");
  const row = el("div", {},
    el("div", { class: "mod" },
      el("div", {},
        el("div", { class: "mod-title" }, dot(kind), name),
        el("ul", { class: "routes" }, ...routes.map(r => {
          const i = r.indexOf(" ");
          return el("li", {}, el("span", { class: "method" }, r.slice(0, i)), el("span", { class: "mono" }, r.slice(i + 1)));
        }))),
      el("div", { class: "mod-dbs" }, dbs),
      pill(kind, label)));
  if (m && m.reason) row.append(el("div", { class: "mod-err" }, el("div", { class: "err" }, m.reason)));
  return row;
}

function keysBlock(c) {
  const head = el("div", { class: "block-head" },
    el("div", {}, el("div", { class: "block-title" }, "API keys"),
      el("div", { class: "block-sub" }, "The app sends one of these as  Authorization: Bearer <key>")));
  const add = el("button", { type: "button", class: "btn btn-primary btn-sm" }, "+ New key");
  add.addEventListener("click", () => openNewKey(c.name));
  head.append(add);
  if (c.keys.length === 0) {
    return el("div", {}, head, el("div", { class: "empty" },
      el("strong", {}, "No keys yet. "),
      `${c.name} cannot call the proxy until you create one.`));
  }
  const rows = c.keys.map(k => {
    const row = el("div", { class: "key" },
      el("div", { class: "key-name" },
        el("span", { class: "key-icon", "aria-hidden": "true" }, "⚿"),
        el("div", { class: "key-text" },
          el("div", { class: "key-label" }, k.label || "Unnamed key"),
          el("div", { class: "mono key-id" }, k.id))),
      el("div", { class: "key-meta" },
        "created " + ago(k.created_at),
        " · last used " + ago(k.last_used)));
    const del = el("button", { type: "button", class: "btn btn-soft-danger" }, "Revoke");
    del.addEventListener("click", () => openRevoke(c.name, k));
    row.append(del);
    return row;
  });
  return el("div", {}, head, el("div", { class: "list" }, ...rows));
}

function renderClients(s) {
  const box = $("clients");
  const modByName = Object.fromEntries(s.modules.map(m => [m.name, m]));
  const dbByName = Object.fromEntries(s.databases.map(d => [d.name, d]));
  $("clients-note").textContent = "click a client to see its modules and keys";

  const unused = s.modules.filter(m => m.clients.length === 0).map(m => m.name);
  $("unused-modules").hidden = unused.length === 0;
  $("unused-modules").textContent = unused.length ? "Modules no client uses: " + unused.join(", ") : "";

  if (s.clients.length === 0) {
    box.replaceChildren(el("div", { class: "empty" }, "No clients in config.yaml."));
    return;
  }
  box.replaceChildren(...s.clients.map(c => {
    const status = c.status === "active" ? pill("ok", "Active")
      : c.status === "expired" ? pill("warn", "Expired") : pill("bad", "Disabled");
    const states = c.modules.map(n => moduleState(modByName[n])[0]);
    const okCount = states.filter(k => k === "ok").length;
    const health = el("span", { class: "health", title: `${okCount} of ${c.modules.length} modules working` },
      ...states.map(k => dot(k)),
      el("span", { class: "muted" }, `${c.modules.length} module${c.modules.length === 1 ? "" : "s"}`));

    const summary = el("summary", {},
      el("span", { class: "chev", "aria-hidden": "true" }),
      el("span", { class: "client-name" }, c.name),
      status,
      health,
      el("span", { class: "stat", title: c.last_seen ? new Date(c.last_seen).toLocaleString() : "" },
        el("span", { class: "muted" }, "Last request"), ago(c.last_seen)),
      el("span", { class: "stat num" }, el("span", { class: "muted" }, "Requests"), c.requests.toLocaleString()),
      el("span", { class: "stat num" + (c.denied ? " bad" : "") }, el("span", { class: "muted" }, "Refused"), c.denied.toLocaleString()));

    const body = el("div", { class: "client-body" },
      el("div", {},
        el("div", { class: "block-head" }, el("div", { class: "block-title" }, "Modules")),
        el("div", { class: "list" }, ...c.modules.map(n => moduleRow(n, modByName[n], dbByName)))),
      keysBlock(c),
      el("div", { class: "limits" }, el("span", { class: "muted" }, "Limits"), c.limits === "-" ? "none" : c.limits));

    const d = el("details", { class: "client" }, summary, body);
    if (openClients.has(c.name)) d.open = true;
    d.addEventListener("toggle", () => d.open ? openClients.add(c.name) : openClients.delete(c.name));
    return d;
  }));
}

function renderDatabases(dbs) {
  const box = $("databases");
  const used = dbs.filter(d => d.status !== "unused");
  const ok = used.filter(d => d.status === "ok").length;
  const unused = dbs.length - used.length;
  $("db-note").textContent = dbs.length ? `${ok} of ${used.length} connected` + (unused ? ` · ${unused} not used` : "") : "";
  if (dbs.length === 0) { box.replaceChildren(el("div", { class: "empty" }, "No databases in config.yaml.")); return; }
  box.replaceChildren(...dbs.map(d => {
    const kind = d.status === "ok" ? "ok" : d.status === "error" ? "bad" : "idle";
    const label = d.status === "ok" ? "Connected" : d.status === "error" ? "Not connected" : "Not used";
    const card = el("div", { class: "card" + (kind === "bad" ? " is-bad" : "") },
      el("div", { class: "card-head" },
        el("div", { class: "card-title" }, dot(kind, true), d.name),
        pill(kind, label)),
      el("div", { class: "kv" },
        el("span", { class: "k" }, "Address"), el("span", { class: "mono" }, d.target),
        d.latency_ms != null ? el("span", { class: "k" }, "Ping") : null,
        d.latency_ms != null ? el("span", {}, d.latency_ms + " ms") : null,
        el("span", { class: "k" }, "Used by"), chips(d.used_by, "no module")));
    if (d.error) card.append(el("div", { class: "err" }, d.error));
    return card;
  }));
}

function renderOverall(s) {
  const o = $("overall");
  const good = s.overall === "ok";
  o.className = "pill " + (good ? "pill-ok" : "pill-bad");
  o.replaceChildren(dot(good ? "ok" : "bad"), good ? "All systems working" : "Something needs attention");
  $("footer").textContent = "Running since " + new Date(s.started_at).toLocaleString() + " · refreshes every 5 s";
}

function showBanner(text) {
  const b = $("banner");
  b.hidden = !text;
  b.textContent = text || "";
}

async function refresh() {
  try {
    const r = await fetch("api/status", { cache: "no-store", credentials: "same-origin" });
    if (!r.ok) throw new Error("HTTP " + r.status);
    const s = await r.json();
    lastCheck = new Date(s.checked_at);
    showBanner(null);
    renderOverall(s);
    renderTiles(s);
    renderClients(s);
    renderDatabases(s.databases);
  } catch (e) {
    showBanner("Cannot reach the proxy (" + e.message + "). Retrying…");
    $("overall").className = "pill pill-bad";
    $("overall").textContent = "Proxy unreachable";
  }
  tick();
}

function tick() {
  $("updated").textContent = lastCheck ? "Updated " + ago(lastCheck.toISOString()) : "";
}

$("refresh").addEventListener("click", refresh);
refresh();
setInterval(refresh, REFRESH_MS);
setInterval(tick, 1000);
