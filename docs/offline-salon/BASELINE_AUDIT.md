# Offline Salon Phase 1 — Baseline Audit

Audit date: 2026-12-17 (Asia/Tehran)

## Repository facts

- Remote: `https://github.com/khosravi1977/textile-erp-cloud.git`.
- Branch: `feat/offline-salon-pwa`, based on `origin/main` at `30347c8` after rebasing the in-progress work.
- The worktree is intentionally dirty: the offline-salon implementation is uncommitted and is the subject of this change.
- Operational service: `operational_cycle_go`; Go module: `textile-operational-cycle`; Go version: 1.21.
- Portal routes `/operational/*` to the operational service, so the standalone PWA can be mounted by that service at `/offline-salon/` and reached publicly at `/operational/offline-salon/`.
- Existing production roll authority is the `salon` table and its existing validation/stock/formula helpers in `operational_cycle_go/cmd/server`.
- Existing authentication is the operational session cookie plus the `salon` menu authorization check.

## Evidence inspected

- `operational_cycle_go/cmd/server/main.go`: route registration, migrations, session authorization, salon write path and shared stock/formula helpers.
- `portal_server/main.go`: operational proxy and module gate; portal HTML asset rewriting requires a relative PWA base and a non-`assets` build directory.
- `operational_cycle_go/Dockerfile`: existing image copies `web/dist`, so offline assets must be emitted below `operational_cycle_go/web/dist/offline-salon/`.
- `AGENTS.md` and `fw.sh`: file ceilings, dependency approval, migration safety, CI/firewall and validation requirements.
- `F:/download/Downloads/MASTER_PROMPT_Offline_Salon_PWA_v2.0.md`: phase-1 scope, server-authoritative rules, durable local outbox, idempotent sync, tenant isolation and release gates.
- `F:/zcode-tmp/temp/offline-salon-phase1-plan.md`: implementation contract derived from the repository inspection.

## Current implementation state

- New server seams exist for bootstrap, code leases, sync, additive schema creation, production-roll dispatch and static asset serving.
- The frontend is a standalone Vite/vanilla PWA with a SQLite WASM worker, IndexedDB fallback, local outbox, retry engine, Persian RTL UI, manifest and service worker.
- The status view provides a redacted support-diagnostics export without credentials or business payloads.
- The implementation is not yet release-ready: tests/build/firewall evidence and endpoint-level regression coverage must pass before review.

## Open risks and gates

1. Verify the rebased Go code compiles and all existing operational tests remain green.
2. Verify the browser bundle, service-worker asset manifest and SQLite fallback build without runtime CDN dependencies.
3. Add or repair tests for bootstrap authorization, lease uniqueness, idempotent sync, tenant scoping and static path safety.
4. Run `bash fw.sh verify`; any red guard is a release blocker.
5. Staging acceptance, backup verification, rollback readiness and production approval remain required before deployment.

No customer data was modified by this audit. No production deployment was performed.
