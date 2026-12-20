/* Outbox queue persistence. All functions take the worker-owned oo1 DB and are
 * synchronous; the worker wraps multi-statement calls in one transaction. */

import { errorMessage } from '../domain/errors.js';
import { OUTBOX_STATUS } from '../domain/outboxState.js';
import { appendSyncLog, getLastUser, setMeta } from './meta.js';
import { bumpLeaseForCode } from './leases.js';

function toIso(now) {
  const date = now instanceof Date ? now : new Date(now);
  return Number.isFinite(date.getTime()) ? date.toISOString() : new Date().toISOString();
}

export function getOutboxByUuid(db, clientUuid) {
  return db.selectObject('SELECT * FROM outbox WHERE client_uuid = ?', [String(clientUuid || '')]) || null;
}

export function insertOutbox(db, row = {}) {
  const stamp = toIso(new Date());
  db.exec({
    sql: `INSERT INTO outbox(client_uuid, entity_type, roll_code, lease_id, payload_json, payload_hash,
            status, attempts, last_error, error_code, error_message, server_id, resubmit_of, superseded_by,
            created_at, updated_at, synced_at)
          VALUES(?, ?, ?, ?, ?, ?, ?, 0, NULL, NULL, NULL, NULL, ?, NULL, ?, ?, NULL)`,
    bind: [
      String(row.client_uuid),
      String(row.entity_type || 'production_roll'),
      row.roll_code == null ? null : Number(row.roll_code),
      row.lease_id || null,
      String(row.payload_json || '{}'),
      String(row.payload_hash || ''),
      String(row.status || OUTBOX_STATUS.PENDING),
      row.resubmit_of || null,
      String(row.created_at || stamp),
      String(row.updated_at || row.created_at || stamp),
    ],
  });
  return Number(db.selectValue('SELECT last_insert_rowid()') || 0);
}

export function enqueue(db, row = {}) {
  const id = insertOutbox(db, row);
  return { id, client_uuid: String(row.client_uuid) };
}

/* pending -> sending for up to `limit` production_roll rows (FIFO by id). */
export function claimBatch(db, limit = 25, now = new Date()) {
  const max = Math.max(1, Math.min(50, Math.trunc(Number(limit) || 25)));
  const username = String(getLastUser(db)?.username || '');
  const rows = db.selectObjects(
    `SELECT id, client_uuid, entity_type, roll_code, lease_id, payload_json, payload_hash, created_at
     FROM outbox
     WHERE status = 'pending' AND entity_type = 'production_roll'
     AND (? = '' OR EXISTS (SELECT 1 FROM code_leases l WHERE l.lease_id=outbox.lease_id AND l.username=?))
     ORDER BY id ASC LIMIT ?`,
    [username, username, max]
  );
  if (!rows.length) return [];
  const stamp = toIso(now);
  const marks = rows.map(() => '?').join(',');
  const ids = rows.map((row) => Number(row.id));
  db.exec({
    sql: `UPDATE outbox SET status = 'sending', updated_at = ? WHERE status = 'pending' AND id IN (${marks})`,
    bind: [stamp, ...ids],
  });
  const uuids = rows.map((row) => String(row.client_uuid));
  const uuidMarks = uuids.map(() => '?').join(',');
  db.exec({
    sql: `UPDATE rolls SET status = 'sending', updated_at = ? WHERE client_uuid IN (${uuidMarks})`,
    bind: [stamp, ...uuids],
  });
  return rows;
}

/* Applies one 200 response: synced rows leave the queue, rejected rows stay for
 * review, claimed rows without a result go back to pending. */
export function applySyncResults(db, results = [], now = new Date()) {
  const stamp = toIso(now);
  const summary = { synced: 0, rejected: 0, pending: 0, unmatched: 0, total: 0 };
  const list = Array.isArray(results) ? results : [];
  const seen = new Set();

  for (const result of list) {
    const uuid = String((result && result.client_uuid) || '');
    if (!uuid) continue;
    seen.add(uuid);
    const row = db.selectObject('SELECT id, client_uuid, roll_code, lease_id FROM outbox WHERE client_uuid = ?', [uuid]);
    if (!row) {
      summary.unmatched += 1;
      continue;
    }
    if (result.status === OUTBOX_STATUS.SYNCED) {
      const serverId = result.server_id == null ? null : Number(result.server_id);
      db.exec({
        sql: `UPDATE outbox SET status = 'synced', server_id = ?, error_code = NULL, error_message = NULL,
                last_error = NULL, synced_at = ?, updated_at = ? WHERE client_uuid = ?`,
        bind: [serverId, stamp, stamp, uuid],
      });
      db.exec({
        sql: `UPDATE rolls SET status = 'synced', server_id = ?, synced_at = ?, error_code = NULL,
                error_message = NULL, updated_at = ? WHERE client_uuid = ?`,
        bind: [serverId, stamp, stamp, uuid],
      });
      const rollCode = result.roll_code == null ? row.roll_code : Number(result.roll_code);
      if (row.lease_id && rollCode != null && Number.isFinite(rollCode)) {
        bumpLeaseForCode(db, String(row.lease_id), rollCode, stamp);
      }
      summary.synced += 1;
      summary.total += 1;
    } else if (result.status === OUTBOX_STATUS.REJECTED) {
      const code = String(result.error_code || 'VALIDATION_FAILED');
      const message = result.error_message ? String(result.error_message) : errorMessage(code);
      db.exec({
        sql: `UPDATE outbox SET status = 'rejected', error_code = ?, error_message = ?, last_error = ?,
                updated_at = ? WHERE client_uuid = ?`,
        bind: [code, message, message, stamp, uuid],
      });
      db.exec({
        sql: `UPDATE rolls SET status = 'rejected', error_code = ?, error_message = ?, updated_at = ?
              WHERE client_uuid = ?`,
        bind: [code, message, stamp, uuid],
      });
      summary.rejected += 1;
      summary.total += 1;
    }
  }

  /* Claimed rows the server did not answer for stay pending; next run retries. */
  const leftover = db.selectObjects("SELECT client_uuid FROM outbox WHERE status = 'sending'");
  for (const row of leftover) {
    if (seen.has(String(row.client_uuid))) continue;
    db.exec({
      sql: "UPDATE outbox SET status = 'pending', attempts = attempts + 1, updated_at = ? WHERE client_uuid = ?",
      bind: [stamp, String(row.client_uuid)],
    });
    db.exec({
      sql: "UPDATE rolls SET status = 'pending', updated_at = ? WHERE client_uuid = ?",
      bind: [stamp, String(row.client_uuid)],
    });
    summary.pending += 1;
  }

  setMeta(db, 'last_sync_at', stamp);
  setMeta(db, 'last_sync_error', '');
  setMeta(db, 'backoff_until', '0');
  setMeta(db, 'sync_attempts', '0');
  appendSyncLog(db, {
    at: stamp,
    kind: 'sync',
    sent: list.length,
    synced: summary.synced,
    rejected: summary.rejected,
    error: summary.pending ? 'unmatched records returned to pending' : null,
  });
  return summary;
}

/* sending -> pending after network / 5xx / auth / 400 failures. */
export function revertSending(db, ids = [], errorText = '', now = new Date()) {
  const clean = (Array.isArray(ids) ? ids : []).map((id) => Number(id)).filter((id) => Number.isFinite(id));
  if (!clean.length) return 0;
  const stamp = toIso(now);
  const marks = clean.map(() => '?').join(',');
  db.exec({
    sql: `UPDATE rolls SET status = 'pending', updated_at = ?
          WHERE client_uuid IN (SELECT client_uuid FROM outbox WHERE id IN (${marks}))`,
    bind: [stamp, ...clean],
  });
  db.exec({
    sql: `UPDATE outbox SET status = 'pending', attempts = attempts + 1, last_error = ?, updated_at = ?
          WHERE status = 'sending' AND id IN (${marks})`,
    bind: [errorText || null, stamp, ...clean],
  });
  return db.changes();
}

/* Crash / reload recovery: every lingering sending row returns to pending. */
export function recoverStaleSending(db, now = new Date()) {
  const stamp = toIso(now);
  const stale = db.selectObjects("SELECT client_uuid FROM outbox WHERE status = 'sending'");
  if (!stale.length) return 0;
  db.exec({
    sql: `UPDATE rolls SET status = 'pending', updated_at = ?
          WHERE status = 'sending' AND client_uuid IN (SELECT client_uuid FROM outbox WHERE status = 'sending')`,
    bind: [stamp],
  });
  db.exec({
    sql: `UPDATE outbox SET status = 'pending', updated_at = ? WHERE status = 'sending'`,
    bind: [stamp],
  });
  return stale.length;
}

export function retrySending(db, ids = [], errorText = '', now = new Date()) {
  const clean = (Array.isArray(ids) ? ids : []).map((id) => Number(id)).filter((id) => Number.isFinite(id));
  if (!clean.length) return 0;
  const stamp = toIso(now);
  const marks = clean.map(() => '?').join(',');
  db.exec({
    sql: `UPDATE outbox SET status = 'pending', last_error = ?, updated_at = ?
          WHERE status = 'sending' AND id IN (${marks})`,
    bind: [errorText || null, stamp, ...clean],
  });
  return db.changes();
}

export function outboxCounts(db) {
  const counts = { pending: 0, sending: 0, synced: 0, rejected: 0, total: 0 };
  const rows = db.selectObjects('SELECT status, COUNT(*) AS count FROM outbox GROUP BY status');
  for (const row of rows) {
    const key = String(row.status);
    const count = Number(row.count || 0);
    if (Object.prototype.hasOwnProperty.call(counts, key)) counts[key] = count;
    counts.total += count;
  }
  return counts;
}

/* Rejected rows still awaiting review (not superseded by a resubmission and not
 * archived), joined with rolls by roll_code for display/prefill. */
export function listRejected(db) {
  return db.selectObjects(
    `SELECT o.client_uuid, o.entity_type, o.roll_code, o.lease_id, o.payload_json, o.payload_hash,
            o.error_code, o.error_message, o.attempts, o.resubmit_of, o.created_at, o.updated_at,
            r.machine, r.kala_id, r.kala, r.metr, r.weight, r.ham_pod, r.ham_chelle, r.shom_chelle,
            r.chelle_id, r.tar_percent, r.pod_percent, r.tarikh, r.captured_at, r.created_by,
            r.status AS roll_status
     FROM outbox o
     LEFT JOIN rolls r ON r.roll_code = o.roll_code
     WHERE o.status = 'rejected' AND (o.superseded_by IS NULL OR o.superseded_by = '')
     ORDER BY o.id DESC`
  );
}

export function markSuperseded(db, oldClientUuid, newClientUuid, now = new Date()) {
  db.exec({
    sql: `UPDATE outbox SET superseded_by = ?, updated_at = ?
          WHERE client_uuid = ? AND status = 'rejected' AND superseded_by IS NULL`,
    bind: [String(newClientUuid), toIso(now), String(oldClientUuid)],
  });
  return db.changes();
}

export function archiveRejected(db, clientUuid, now = new Date()) {
  db.exec({
    sql: `UPDATE outbox SET superseded_by = 'archived', updated_at = ?
          WHERE client_uuid = ? AND status = 'rejected' AND superseded_by IS NULL`,
    bind: [toIso(now), String(clientUuid)],
  });
  return db.changes();
}

export function listSyncLog(db, limit = 20) {
  return db.selectObjects('SELECT * FROM sync_log ORDER BY id DESC LIMIT ?', [Math.max(1, Number(limit) || 20)]);
}

export default {
  getOutboxByUuid,
  insertOutbox,
  enqueue,
  claimBatch,
  applySyncResults,
  revertSending,
  recoverStaleSending,
  retrySending,
  outboxCounts,
  listRejected,
  markSuperseded,
  archiveRejected,
  listSyncLog,
};
