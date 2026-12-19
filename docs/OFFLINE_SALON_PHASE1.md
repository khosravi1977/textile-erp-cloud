# Offline Salon PWA — Phase 1 (ثبت طاقه سالن تولید)

Standalone offline-first PWA served by `operational_cycle_go` at `/offline-salon/`
(public URL through the portal: `/operational/offline-salon/`).

- The main operational web app keeps its existing workflows and now exposes an «نصب اپ آفلاین سالن» action in the operational sidebar.
- Phase 1 scope: production roll entry (طاقه) only. Exit invoice/loading is **not** implemented;
  the schema and API are intentionally generic (`entity_type`, `offline_sync_receipts`,
  `rolls`, dispatcher map) so phase 2 can add `exit_invoice` without redesign.
- Public path through portal: `https://<host>/operational/offline-salon/`
- Direct internal path: `http://<operational-host>:8091/offline-salon/`
- Build output: `operational_cycle_go/web/dist/offline-salon/` (copied by the existing Dockerfile).
- Source: `operational_cycle_go/offline_salon_web/` (own package.json, Vite build, vitest).

## Installation from the operational app

- Users with access to the `salon` menu see «نصب اپ آفلاین سالن» in the operational sidebar.
- Selecting it opens the offline PWA in the same application flow with the install action ready;
  users do not need to copy or type a second URL.
- The browser's native installation prompt creates a standalone app whose start URL is
  `/operational/offline-salon/`. If the browser does not expose the native prompt, the page
  explains how to use the browser's «Install app» / «Add to Home screen» action.

## Access and auth

- All API endpoints require an operational session cookie (`operational_session`) and the
  `salon` menu (`a.requireMenu("salon", ...)`). Portal `owner`/`manager` have `salon`;
  `viewer`/`accountant` do not.
- The page itself is protected by the portal's `requireModuleAccess("operational")` on `/operational/*`;
  the static handler on the operational server does not add a second auth layer (same exposure as
  the existing main app on the internal `:8091` port).
- Sessions are in-memory on the server: after a restart/deploy the sync engine pauses on 401
  with a Persian message and resumes after re-login. The outbox keeps captured rolls.
- Leases are bound to the username that created them; a roll synced by a different user is rejected
  with `LEASE_OWNER_MISMATCH` (the device must log in with the same user).

## New npm dependencies (approved spec)

`operational_cycle_go/offline_salon_web/package.json` (exact pinned versions):

- `@sqlite.org/sqlite-wasm` — official SQLite WASM build, run in a dedicated module Web Worker.
- `jsbarcode` `3.11.6` — same library/version as the main operational web app for CODE128 labels.
- dev: `vite` (same exact 5.4.x line as `operational_cycle_go/web/package-lock.json`), `vitest` 2.x.

No React, no router, no UI kit, no date library, no CDN fonts/assets at runtime.

## Server API contract (`contract_version = 1`)

Envelope: JSON UTF-8, `success` boolean, Persian `error` message on failure. Wrong method -> 405,
no session -> 401, no `salon` menu -> 403.

### `GET /api/offline-salon/bootstrap?device_id=<id>`

Returns the full reference snapshot needed by the form:

- `contract_version`, `snapshot_version` (`<generated_at>-<first 16 hex of sha256>`),
  `generated_at` (UTC RFC3339), `user`, `label` (`header`, `default_header`), `label_headers`.
- `machines[]`: `machine`, `formula` (`tar_percent`, `pod_percent`), `active_chelle`
  (latest `gere` row joined to `chelle`, fallback to `chelle.machin_chelle`), `recent_chelles` (2),
  and `last_roll`: the newest `salon` production roll of that machine with `roll_code`, `tarikh`,
  `kala_id`, `kala`, `chelle_id`, `shom_chelle`, `ham_chelle`, `ham_pod`, `tar_percent`,
  `pod_percent` (normalized with server formula rules; `kala_id` resolves the product by name and
  missing `chelle_id`/`shom_chelle`/`ham_chelle` fall back to the linked `chelle` row). `null` when
  the machine has no production roll. `last_roll` participates in `snapshot_version` digesting, so
  a new production roll changes the snapshot version and the PWA refreshes its references.
- `products[]`: `id`, `name` (from `kala_name`).
- `chelles[]`: union of active + recent + `last_roll` chelles across machines, with `warp_balance`,
  `weft_balance`, `weft_shortage` (computed with the same stock functions as the main app) and
  `pod_options[]` (`hambaft`, `yarn`, `owner`, `balance`, `available`, `selectable`).
- `formulas`: `chelle_formulas[]` for snapshot chelles (including the last-roll chelles),
  `machine_formulas[]` (all).
- `leases[]`: active `production_roll` leases of the given `device_id` with
  `next_code <= end_code`.

#### Weft priority reservation (offline rolls first)

When the request carries a valid `device_id`, bootstrap computes and locks the weft (`هم‌بافت پود`)
that this device is about to see, so offline rolls cannot fail with a weft stock shortage after
online production consumed the same stock:

- Inside `lockSalonMaterials`, the device's previous reservation rows are replaced atomically
  (refresh never doubles a hold). Other devices' active reservations are deducted first; the
  remaining physical weft of each chelle/`hambaft` batch (capped by the aggregate weft balance) is
  stored in `offline_weft_reservations` as `locked_kg` and returned to the client as that device's
  reserved amount.
- Snapshot numbers are the device's reserved view: `chelles[].weft_balance` is the reserved total
  for that scope, and `pod_options[].balance` / `available` / `selectable` reflect the reserved
  amount after other devices' holds. The offline app's local estimate therefore consumes the
  device's own reservation.
- Online production (`POST /api/salon` create/edit), hall yarn reductions (`nakh_salon`
  edits/deletes/returns), `production_waste` entry, pod carryover, and applying a machine formula
  to existing rolls all subtract active reservations. When they would eat into reserved weft they
  return HTTP 409 with a Persian message directing the operator to allocate more weft via
  «ورود نخ سالن» (`POST /api/nakh-salon`, `vor_khor:"vorud"`). Added weft immediately increases
  online availability while the offline hold stays intact.
- `GET /api/salon/pod-options/<machine>/<chelle_id>` remains backward compatible and adds
  `items[].locked`, `weft_locked`, and `weft_unreserved`.
- `POST /api/offline-salon/sync` validates a device's roll against its own reservation plus
  genuinely unreserved stock (never another device's hold) and decrements that device's
  `locked_kg` by the consumed weft inside the same transaction after the roll commits. Idempotent
  replays and rejected records never decrement the hold. Unused reservation remains locked for the
  device's remaining offline rolls.

### `POST /api/offline-salon/code-lease`

Request: `{device_id, entity_type:"production_roll", need:"ensure"|"more", existing_lease_id?, client_next_code?, count?}`.

- `device_id`: 8–80 chars `[A-Za-z0-9_.:-]`.
- `count` clamped to `[1, 100]`, default 25.
- `ensure`: reuse active lease if it still has codes (`next <= end`); `more`: reuse if remaining >= count.
- `client_next_code` only advances `next_code` monotonically within `[start, end+1]`.
- New blocks start at 1 + max(`MAX(salon.id_salon)`, `MAX(offline_code_leases.end_code)`) inside a
  transaction serialized with the main `salon` POST via `lockSalonMaterials`.
- Reserved ranges are never reissued; exhausted ranges stay as watermark evidence.
- Response: `{success, contract_version, reused, lease:{lease_id, entity_type, device_id, start_code,
  end_code, next_code, status, issued_at, updated_at}, remaining}`.

Main-app compatibility: `GET /api/next-salon-id` and `POST /api/salon` use the same watermark helper
(`nextSalonCode` / `nextSalonCodeTx`) and therefore skip reserved offline blocks. Gaps are safe
because reports are join-based.

### `POST /api/offline-salon/sync`

Request: `{device_id, app_version?, batch_id?, records:[{client_uuid, entity_type, client_seq?,
captured_at?, lease_id, roll_code, payload_hash, payload:{...}}]}`.

- `records` length 1..50; duplicate `client_uuid` inside one batch: first is processed,
  later ones get `rejected` / `DUPLICATE_IN_BATCH`.
- `payload_hash` is 64 lowercase hex characters (SHA-256 of canonical JSON payload; sorted keys).
- Per record, in request order, each in its own transaction:
  1. Receipt lookup by `client_uuid`: same hash -> stored outcome returned with `idempotent:true`
     (no DB write); different hash -> `rejected` / `IDEMPOTENCY_KEY_REUSED` / `idempotent:true`.
  2. Dispatch via `offlineEntityHandlers[entity_type]`; phase 1 registers `production_roll` only;
     unknown -> persisted rejected receipt `UNSUPPORTED_ENTITY`.
  3. Deterministic rejections are persisted as immutable receipts. Transient DB errors abort the
     batch with HTTP 500 and no receipt for the failed record; the client retries the full batch
     and already-committed records return idempotent.
- Response HTTP 200 even when all records are rejected:
  `{success:true, contract_version:1, batch_id, server_time, results:[{client_uuid, entity_type,
  status:"synced"|"rejected", server_id?, roll_code?, error_code?, error_message?, idempotent}]}`.

#### `production_roll` authoritative rules

Reuses the same helpers and Persian messages as the main `POST /api/salon`:

1. `canonicalMachineNumber`, `nameByID("kala_name", ...)`, required fields (`metr>0`, `weight>0`,
   machine, ham_pod, ham_chelle, shom_chelle) -> `VALIDATION_FAILED` / `"اطلاعات تولید کامل نیست"`.
2. Lease validation (`lease_id`, device, entity, `start<=roll_code<=end`):
   `CODE_NOT_LEASED`; `revoked` -> `CODE_LEASE_REVOKED`; `exhausted` still allowed for codes inside
   the range; owner mismatch -> `LEASE_OWNER_MISMATCH`.
3. `salon.id_salon` uniqueness -> `DUPLICATE_CODE`.
4. `productionChelleInfo` (active chelle on machine + shom/hambaft match) -> `STALE_REFERENCE`.
5. Formula: `resolveChelleFormula`; invalid percentages are substituted from the known formula;
   unknown formula requires `formula_confirmed` -> `FORMULA_REQUIRED`; configured formula changed
   since client snapshot and `formula_source != "manual"` -> `FORMULA_STALE` (stricter offline-only
   rule); invalid sum/both-positive rules -> `VALIDATION_FAILED`.
6. Transaction: `lockSalonMaterials`, receipt/code re-check, `readSalonMaterialStock`, warp/weft
   stock checks (`STOCK_INSUFFICIENT`, exact existing messages) with the reservation-aware
   `checkOfflineSalonWeftTx` (own reservation + unreserved stock only), `saveChelleFormulaTx`,
   `INSERT INTO salon` with `id_salon = roll_code` and `user_salon` from session,
   `rollConflict`, `rebuildConsumptionTx`, `decrementOfflineWeftLock` for the consumed weft,
   monotonic lease `next_code` update + `exhausted` status,
   `INSERT INTO offline_sync_receipts` (`synced`).
7. `tarikh`: payload `YYYY/MM/DD` (Jalali) preserved when valid, otherwise server `jalaliToday()`.

Phase 2 extension: `offlineEntityHandlers["exit_invoice"]` (payload with `roll_codes []int`,
invoice fields) wrapping the same validation as the main `outInvoice` handler; lease endpoint
accepts new entity types by adding them to its allowed set.

### Static handler `/offline-salon/`

- `GET`/`HEAD` only. Serves built files from `web/dist/offline-salon/` relative to CWD
  (override: `OFFLINE_SALON_DIST`). `/offline-salon/` and `/offline-salon/index.html` -> `index.html`
  with `Cache-Control: no-cache`; `sw.js` -> `application/javascript; charset=utf-8`,
  `Cache-Control: no-cache`, `Service-Worker-Allowed: /offline-salon/`;
  `manifest.webmanifest` and `asset-manifest.json` are no-cache; `icons/*` and `static/*` are immutable.
  Path traversal is rejected; unknown paths -> 404 (no SPA fallback).

**Portal coupling:** `portal_server` `injectPortalConfig` rewrites `src="/assets/`,
`src="./assets/`, `href="/assets/`, `href="./assets/` in any `/operational` HTML and forces
`Cache-Control: no-store`. Therefore the offline build uses `base: './'`, `assetsDir: 'static'`,
and a contract test asserts no `assets/` references in `index.html`. Offline caching is done
exclusively by the app's service worker Cache Storage, which is unaffected by `no-store`.

## New server tables (additive, created in `migrateOfflineSalon()` per tenant)

```sql
CREATE TABLE IF NOT EXISTS offline_devices (
  device_id TEXT PRIMARY KEY, username TEXT NOT NULL, label TEXT, app_version TEXT,
  first_seen_at TEXT NOT NULL, last_seen_at TEXT NOT NULL, last_sync_at TEXT
);
CREATE TABLE IF NOT EXISTS offline_code_leases (
  id INTEGER PRIMARY KEY AUTOINCREMENT, lease_id TEXT NOT NULL UNIQUE, device_id TEXT NOT NULL,
  username TEXT NOT NULL, entity_type TEXT NOT NULL DEFAULT 'production_roll',
  start_code INTEGER NOT NULL, end_code INTEGER NOT NULL, next_code INTEGER NOT NULL,
  status TEXT NOT NULL DEFAULT 'active', created_at TEXT NOT NULL, updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_offline_code_leases_device ON offline_code_leases(device_id, entity_type, status);
CREATE INDEX IF NOT EXISTS idx_offline_code_leases_range ON offline_code_leases(start_code, end_code);
CREATE TABLE IF NOT EXISTS offline_sync_receipts (
  id INTEGER PRIMARY KEY AUTOINCREMENT, client_uuid TEXT NOT NULL UNIQUE, entity_type TEXT NOT NULL,
  device_id TEXT NOT NULL, username TEXT NOT NULL, status TEXT NOT NULL, server_id INTEGER,
  error_code TEXT, error_message TEXT, payload_hash TEXT NOT NULL,
  created_at TEXT NOT NULL, updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_offline_sync_receipts_device ON offline_sync_receipts(device_id, status);
CREATE INDEX IF NOT EXISTS idx_offline_sync_receipts_entity ON offline_sync_receipts(entity_type, server_id);
CREATE TABLE IF NOT EXISTS offline_weft_reservations (
  id INTEGER PRIMARY KEY AUTOINCREMENT, device_id TEXT NOT NULL, machine TEXT NOT NULL,
  chelle_id INTEGER NOT NULL, shom_chelle TEXT NOT NULL, hambaft TEXT NOT NULL,
  locked_kg REAL NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_offline_weft_reservations_key
  ON offline_weft_reservations(device_id, machine, chelle_id, shom_chelle, hambaft);
CREATE INDEX IF NOT EXISTS idx_offline_weft_reservations_scope
  ON offline_weft_reservations(machine, chelle_id, hambaft);
```

All DDL goes through `ddl(dialect, stmt)` (SQLite `AUTOINCREMENT` -> Postgres `BIGSERIAL`), all SQL
uses `?` placeholders and existing `rebind` helpers. Rollback plan: these tables are additive and not
read by the existing main app; old app versions can run against the migrated schema. Dropping them
is a manual forward-only cleanup and is not part of normal rollback (do not drop in production).

## Local browser SQLite schema (`schema_version = 1`)

Owned exclusively by the DB Web Worker (SQLite WASM; primary: OPFS VFS, fallback: in-memory +
IndexedDB snapshot after each mutation). Tables:

- `sync_meta(key, value)`: `schema_version`, `device_id`, `snapshot_version`,
  `snapshot_loaded_at`, `last_sync_at`, `last_sync_error`, `backoff_until`, `sync_attempts`,
  `last_user_json`, `active_lease_production_roll`, `storage_mode`.
- Reference mirrors: `ref_machines`, `ref_machine_last_roll`, `ref_chelles`, `ref_pod_options`,
  `ref_products`, `ref_label_headers`, `ref_chelle_formulas`, `ref_machine_formulas`, `ref_label`.
  `ref_machine_last_roll` is an additive table (schema v1 stays compatible with existing local
  databases because `applySchema` runs `CREATE TABLE IF NOT EXISTS` on every open).
- `code_leases(lease_id, entity_type, device_id, start_code, end_code, next_code, status,
  issued_at, updated_at)`.
- `rolls(roll_code PRIMARY KEY, client_uuid UNIQUE, entity_type, lease_id, machine, kala_id, kala,
  metr, weight, ham_pod, ham_chelle, shom_chelle, chelle_id, tar_percent, pod_percent, tarikh,
  captured_at, created_by, status, server_id, error_code, error_message, synced_at, updated_at)`.
- `outbox(id AUTOINCREMENT, client_uuid UNIQUE, entity_type, roll_code, lease_id, payload_json,
  payload_hash, status IN (pending|sending|synced|rejected), attempts, last_error, error_code,
  error_message, server_id, resubmit_of, superseded_by, created_at, updated_at, synced_at)`.
- `sync_log(id, at, kind, batch_id, sent, synced, rejected, error)`.

`rolls` is the local roll list for labels, offline stock estimate and phase 2; `outbox` is the
queue. Enqueue and sync results update both in the same transaction. Only the tab holding the
Web Lock `offline-salon-db-owner` (OPFS allows one connection per origin) runs the DB worker;
other tabs show a blocking Persian card. Sync is additionally single-flight via Web Lock
`offline-salon-sync`.

### Offline roll creation and sync

- Enqueue is atomic (`BEGIN IMMEDIATE`): take `next_code` from active lease (`next_code = next_code+1`,
  mark `exhausted` when passing `end_code`), generate `client_uuid`, canonical `payload_json` +
  `payload_hash`, insert `rolls` + `outbox`. No lease -> `LEASE_EXHAUSTED` and the form is blocked
  until online lease refresh. `roll_code` is final and printed immediately.
- Sync triggers: boot, `online`, tab visible, manual button (ignores backoff), 5-minute timer that
  makes **no request when pending count is 0 or offline**, and after enqueue while online.
- Run: auth check (`/api/session`, portal SSO retry) -> lease ensure/more when missing or remaining
  <= 5 -> best-effort bootstrap refresh when stale/after processing -> batch loop (max 4 x 25) with
  `claimBatch` (pending -> sending), POST sync, `applySyncResults` (synced/rejected), revert on
  network/5xx/401/403/400, exponential backoff 5s..300s with jitter. Stale `sending` rows recover
  to `pending` on boot (server idempotency makes retries safe).
- Rejected records remain visible in the review tab with the server Persian message. «اصلاح و ارسال
  مجدد» keeps the reserved `roll_code`/`lease_id`, creates a new `client_uuid` and outbox row
  (`resubmit_of`), updates the existing `rolls` row, and marks the old rejected outbox row
  `superseded_by`. «بایگانی» sets `superseded_by='archived'`.
- Offline stock numbers are labelled «برآورد آفلاین — کنترل نهایی با سرور». The server is the only
  authority on stock, active chelle, duplicates and formula rules.

### Entry form auto-fill from the previous roll

- The form always loads the complete local reference snapshot (`listRefsForMachine('')`), so
  selecting any machine is synchronous and works offline without an extra DB round-trip.
- When the selected machine has a `last_roll`, machine selection pre-fills the product
  (`kala_id`/`kala`), chelle (`chelle_id`, `shom_chelle`) and warp yarn (`ham_chelle`) from the
  roll (falling back to the linked `chelle` row), the weft yarn (`ham_pod`) from the roll, and
  `tar_percent`/`pod_percent` from the roll when no configured chelle formula matches the selected
  tuple. A configured `beam` or `same_hambaft` formula keeps precedence over historical percentages.
- The previous-roll percentages apply only while the visible product/chelle/warp/weft tuple still
  matches the roll; changing any of them (or editing percentages) re-evaluates the formula lookup
  and drops the fallback. `refresh()` preserves manual percentage edits. Resubmitting a rejected
  roll keeps its recorded values and never auto-overwrites them.
- The previous-roll chelle is included in `snapshot.Chelles` and its formulas, so the offline stock
  estimate and formula lookup work for it even when it is no longer the active beam. Sync still
  validates active chelle, stock and formula rules on the server.

## Operator-facing hardening (four-persona review)

Reviewed as a strict production salon supervisor, an offline/PWA engineer, a data/security auditor
and a UX/accessibility designer. The high-impact gaps they expected an auxiliary capture app to
close are now implemented:

- **Persistent operational notice.** The shell (not only the status tab) now surfaces the single
  most important condition with an action: expired session (`ورود مجدد`), volatile `memory`
  storage, unsupported service worker, last sync error, missing/stale reference snapshot
  (`به‌روزرسانی اطلاعات مرجع`) and a ready PWA update (`بارگذاری نسخه جدید`).
- **Honest manual sync feedback.** `syncEngine.requestSync` returns the run outcome
  (`done|auth|offline|error`, `synced`, `rejected`, `pending`), and every manual sync button awaits
  it and reports the real result instead of always toasting success.
- **Rejection guidance everywhere.** The rejected-roll list, queue cards and the resubmit banner
  in the entry form share one error-code-to-guidance map, so the server reason and the corrective
  action stay visible while the operator fixes the roll.
- **Draft safety.** A partially typed roll is autosaved in `localStorage` and restored after a
  reload or service-worker update. Drafts are discarded on successful submit, reset and logout;
  selections that disappeared from the snapshot are cleared instead of being silently reused.
- **Persian input and preview accuracy.** Metr/weight/percent fields accept Persian/Arabic digits
  and separators (`۱۲۵٫۵`, `٬`), and the label preview refreshes while metr/weight are typed.
- **Accessible validation.** Submit errors focus the `role="alert"` box, mark the offending fields
  with `aria-invalid`/`aria-describedby`, and clear those attributes after a successful submit.
- **No markup from server text.** Blocking/error screens are built with DOM nodes and
  `textContent`, removing the `innerHTML` injection path for server or network error messages.
- **Automatic machine reference refresh.** Entering a machine number applies local snapshot data
  immediately and, when online, triggers a coalesced forced bootstrap refresh in the background.
  The form then reloads references and re-applies the machine's previous roll / pod options
  (`هم‌بافت نخ پود`) from the fresh snapshot, without pressing «همگام‌سازی اکنون». Manual edits made
  while the refresh is in flight are preserved; offline or failed refreshes keep local data.

Evidence: `tests/shell-notice.test.js`, `tests/sync-outcome.test.js`, `tests/rejections.test.js`,
`tests/entry-draft.test.js`, `tests/machine-refs-refresh.test.js` and the extended
`tests/entry-refresh.test.js` cover these paths.

## Known limitations / accepted decisions (phase 1)

- Supported browsers: Chrome/Edge desktop and Android Chrome over HTTPS (OPFS + service worker).
  Fallback memory+IndexedDB works where OPFS is unavailable; iOS Safari storage eviction has no
  guarantee.
- Single active tab per browser profile (OPFS single connection). The second tab is blocked with a
  Persian message; it can take over after the first tab is closed.
- Session is in-memory server-side: after a deploy/restart, syncing pauses until re-login.
- Reserved codes are never reused; rejected or lost rolls leave gaps in `id_salon`. The main app's
  "next code" jumps past reserved blocks (default block 25, low-water 5).
- `FORMULA_STALE` protects offline data from overwriting a formula changed online after the
  snapshot; the operator must re-check percentages or switch to manual formula.
- Weft reservations have no TTL or admin force-release yet. A device's hold is replaced on its
  next bootstrap refresh, decremented as its rolls sync, and removed when its chelle is deleted or
  the cycle is reset. A device that never bootstraps/syncs again keeps its hold until its device
  row is cleared manually (support can inspect `offline_weft_reservations`), so decommissioned
  devices should be refreshed/cleared or their rows removed.
- Reservations are first-come-first-served across devices: if several offline devices need the
  same weft, earlier bootstraps hold it and later devices see only what remains (they receive the
  «ورود نخ سالن» guidance or an offline `STOCK_INSUFFICIENT` once nothing is left).
- Historical server-side data is untouched; no existing rows are modified by migration.
- Label printing uses popup + iframe fallback + print-only DOM fallback; 50x80mm page size.

## Operations / troubleshooting

- `device_id` is shown in the «وضعیت» tab; support can match it against `offline_devices`,
  `offline_code_leases` (range and next code), and `offline_sync_receipts` (idempotency/outcome).
- The «وضعیت» tab exports a redacted JSON support bundle containing app/schema versions,
  storage mode, reference/sync timestamps, queue counts, lease metadata and recent sync
  diagnostics. It excludes credentials, session tokens and business payloads.
- If the offline app shows stale or wrong reference data, use «به‌روزرسانی اطلاعات مرجع» or manual
  sync; offline estimates are never authoritative.
- Deployment: normal `publish-images` -> `deploy-vps` pipeline; no new secrets/config required.
- Build artifacts: `operational_cycle_go/web/dist/offline-salon/` must contain `index.html`, `sw.js`,
  `manifest.webmanifest`, `asset-manifest.json`, `icons/`, `static/` (including SQLite WASM and the
  worker), and must not contain an `assets/` directory.
