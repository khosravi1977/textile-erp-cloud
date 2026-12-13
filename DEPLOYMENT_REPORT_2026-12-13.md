# Textile ERP — Production Deployment Report — 2026-12-13

**Mission:** release merged commit `a43cf3a95746b1cc691637647a3681c6c92e33af`
(PR #153 — *fix(operational): round yarn weights and accept 0.01 kg tolerance*)
to the production VPS with full customer-data protection.

**Final status: `DEPLOYED & HEALTHY`**

## Summary Table

| Item | Result |
|---|---|
| Target commit | `a43cf3a95746b1cc691637647a3681c6c92e33af` |
| Commit running on VPS | `a43cf3a95746b1cc691637647a3681c6c92e33af` (verified: `current` symlink + all four app containers pinned to `sha-a43cf3a…` images) |
| Database backup | **Success** — fresh pre-deploy dump taken 18:29–18:34 UTC |
| Backup validation | **Success** — full restore into scratch DB: exit 0, 0 errors, 486/486 tables; scratch DB dropped afterwards |
| Docker images | **Success** — 4 images published from `publish-images` run 49144298063, pulled and verified by digest |
| Deploy | **Success** — official `deploy-vps` workflow, no manual shortcuts |
| Containers | `textile-erp-financial-api`, `financial-web`, `operational-app`, `portal`, `db`, `db-replica`, `redis` — all **healthy** |
| Health check | **Success** — local `127.0.0.1:8094/health` `ok:true`; public `https://textile.vioraapps.com/health` `ok:true` (incl. `purchaseOrders:ok`, `weavingIntegration:ok`, `telegramReports:ok`); workflow `smoke-production.sh` passed |
| Database connectivity | **Success** — 486 tables, replica container healthy |
| Log review | **Clean** — no errors/fatals/exceptions in app logs after deploy; 0 HTTP 5xx in gateway log |
| Customer data | **Preserved** — exact COUNT(*) match on `journal_vouchers` (5,339), `journal_voucher_lines` (10,714), `financial_workspace_history` (2,401), `bank_transactions` (976); active tables show normal growth only |
| Rollback | **Available** — previous releases `45e1c86f…` and `51cf88e6…` kept on disk with their pinned images still present on the VPS |
| Functional tests | **Success** — boundary tests `TestRoundKilogramToHundredth` and `TestSalonWeightToleranceIsInclusiveAtOneHundredth` passed in CI (`Operational tests`: `ok textile-operational-cycle/cmd/server 5.901s`) |
| Remaining issues | None blocking; see notes |

## Deployment Timeline (UTC)

- **17:58:02** — queued deploy run `49143757941` (prior release `45e1c86f…`, PR #152) began; archive transfer to the VPS was unusually slow (~45 min for a 15 MB archive) but progressing, so no second deploy was started in parallel.
- **18:02:59** — PR #153 merged to `main` as `a43cf3a…`; `publish-images` run `49144298063` built and pushed all images (success).
- **18:07:02** — target deploy run `49144730707` queued (concurrency group `deploy-textile-erp-production`), correctly waiting for the in-flight run.
- **18:49:19** — prior release `45e1c86f…` deployed and healthy (run `49143757941` success).
- **18:50–18:52** — target release deployed via the official pipeline: archive transfer → `docker compose pull` → `docker compose up -d` → health checks → release symlink flip.
- **18:52:44** — run `49144730707` completed **success** (includes public smoke test).

Workflow: `deploy-vps` — <https://github.com/khosravi1977/textile-erp-cloud/actions/runs/49144730707>

## Deployed Images (tag `sha-a43cf3a95746b1cc691637647a3681c6c92e33af`)

| Service | Image | Digest |
|---|---|---|
| financial-api | `ghcr.io/khosravi1977/textile-financial-api:sha-a43cf3a…` | `sha256:9dc741ec9c8f213ebce8b059776358e5b08c1f26d501aab3e350ca9c7e128642` |
| financial-web | `ghcr.io/khosravi1977/textile-financial-web:sha-a43cf3a…` | `sha256:cf50211ac2b90d617993781a501098d51e33040f991e26b7187f75c187c89fbf` |
| operational-app | `ghcr.io/khosravi1977/textile-operational:sha-a43cf3a…` | `sha256:874f5dbd4cdb4216adc9718d28710fda2a247f43216e148e0892c5959afdbe08` |
| portal | `ghcr.io/khosravi1977/textile-portal:sha-a43cf3a…` | `sha256:a5593b32759bd97b6c786a1b77a818440e75b69d241ca933a3322c3511132592` |

## Backup & Rollback Details

- **Backup path (on VPS):** `/opt/backups/predeploy-textile-erp-2026-12-13T18-29-00Z/textile_erp.sql.gz`
  (281,521,910 bytes; `pg_dump --no-owner --no-privileges | gzip -6`; `gzip -t` verified)
- **Restore validation:** restored into throwaway DB `textile_erp_restore_check` (created and dropped only for validation; production DB untouched) — exit 0, zero errors, 486/486 tables, then dropped.
- **Database was never dropped, reset, or migrated.** This release contains no schema migrations; all existing volumes (`textile_erp_postgres_data`, etc.) were preserved.
- **Rollback plan:** re-run the official deploy script for a previous SHA, e.g.
  `sudo /usr/local/sbin/viora-deploy textile-erp 45e1c86f43b9e7d1336bca12ca88daa15c82a2e0 <archive>`
  (previous releases and images for `45e1c86f…` and `51cf88e6…` remain on the VPS). The script's built-in ERR trap also auto-rolls back on any failed step.
- The daily `viora-backup.sh` (03:30) plus dated `/opt/backups/` history remain in place; this extra pre-deploy backup was taken because customers had been active since the 03:34 nightly backup.

## Key Commands Executed (all non-destructive)

- Read-only VPS inspection: `docker ps`, `df`, `free`, `readlink /opt/apps/textile-erp/current`, `ps`, container log greps.
- Backup: `docker exec textile-erp-db pg_dump -U erp_user -d textile_erp --no-owner --no-privileges | gzip -6`.
- Validation: `gunzip -c <dump> | docker exec -i textile-erp-db psql -d textile_erp_restore_check`; `DROP DATABASE` was issued **only** for the scratch DB.
- Deployment itself: performed end-to-end by the official `deploy-vps` workflow (GitHub Actions → `viora-deploy`); no manual container or compose operations were run against production.

## Issues Encountered & Resolutions

1. **In-flight deploy run at mission start** (`49143757941`, deploying the prior release): its archive transfer was very slow but actively progressing. Per mission rules no parallel deploy was started; the queued target run waited on the workflow concurrency group and deployed after it.
2. **First restore-validation attempt was interrupted** — the deploy's routine `docker compose up -d` recreates containers including the DB container, which terminated the in-flight scratch-DB restore. This is expected pipeline behavior (same pattern as the Dec 8 deploy); validation was redone successfully after the final deploy.
3. **Stale psql session** from the interrupted attempt briefly blocked dropping the scratch DB; it was terminated cleanly, then validation re-run.
4. **Row-count comparison query** in the validation script had an ambiguous column; replaced with direct `COUNT(*)` comparisons against the pre-deploy snapshot, which matched exactly.

## Functional Checks Performed

- CI boundary tests for this release (ran on the PR branch and on `main`):
  - `TestRoundKilogramToHundredth` — warp/weft consumption rounding to 0.01 kg.
  - `TestSalonWeightToleranceIsInclusiveAtOneHundredth` — inclusive 0.01 kg tolerance for hall stock and returned yarn.
- Public smoke test (`smoke-production.sh`) verified home, `/health`, `/plans`, `/login` and admin redirect behavior against the production URL.
- No independent test environment exists on the VPS, so no test data was created in customer records, per mission constraints.

## Remaining Items / Notes

- None blocking. Routine monitoring continues via the existing Prometheus/Grafana stack and `viora-watchdog` cron on the VPS.
- Disk usage on the VPS is at 80% (40 GB free) — not caused by this deployment; worth a periodic cleanup pass at some point.
- This report commit is marked `[skip ci]` on purpose: `publish-images` triggers on every push to `main`, and a documentation-only push must not cause an unnecessary image rebuild and production restart.
