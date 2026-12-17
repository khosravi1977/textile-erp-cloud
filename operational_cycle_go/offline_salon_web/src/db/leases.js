/* Local code-lease bookkeeping (offline reserved roll codes). */

import { ERROR_MESSAGES } from '../domain/errors.js';

export const DEFAULT_ENTITY_TYPE = 'production_roll';

function toIso(now) {
  const date = now instanceof Date ? now : new Date(now);
  return Number.isFinite(date.getTime()) ? date.toISOString() : new Date().toISOString();
}

function int(value, fallback = 0) {
  const num = Number(value);
  return Number.isFinite(num) ? Math.trunc(num) : fallback;
}

export function remainingOf(lease) {
  if (!lease) return 0;
  return Math.max(0, int(lease.end_code) - int(lease.next_code) + 1);
}

export function getLease(db, leaseId) {
  if (!leaseId) return null;
  return db.selectObject('SELECT * FROM code_leases WHERE lease_id = ?', [String(leaseId)]) || null;
}

export function getActiveLease(db, entityType = DEFAULT_ENTITY_TYPE) {
  return (
    db.selectObject(
      `SELECT * FROM code_leases
       WHERE entity_type = ? AND status = 'active' AND next_code <= end_code
       ORDER BY updated_at DESC, rowid DESC LIMIT 1`,
      [String(entityType)]
    ) || null
  );
}

export function listLeases(db, entityType = DEFAULT_ENTITY_TYPE) {
  return db.selectObjects('SELECT * FROM code_leases WHERE entity_type = ? ORDER BY start_code DESC', [String(entityType)]);
}

/* Upserts a server-issued lease. `next_code` only ever advances; a lease with
 * remaining codes is never lowered or reused across ranges. */
export function ensureLocalLease(db, lease = {}, now = new Date()) {
  const leaseId = String(lease.lease_id || '').trim();
  if (!leaseId) throw { code: 'VALIDATION_FAILED', message: 'شناسه بازه کد نامعتبر است' };
  const entityType = String(lease.entity_type || DEFAULT_ENTITY_TYPE);
  const deviceId = String(lease.device_id || '');
  const startCode = int(lease.start_code, NaN);
  const endCode = int(lease.end_code, NaN);
  if (!Number.isFinite(startCode) || !Number.isFinite(endCode) || endCode < startCode) {
    throw { code: 'VALIDATION_FAILED', message: 'بازه کد رزروشده نامعتبر است' };
  }
  const stamp = toIso(now);
  const incomingNextRaw = int(lease.next_code, startCode);
  const incomingNext = Math.min(Math.max(startCode, incomingNextRaw), endCode + 1);
  let incomingStatus = String(lease.status || 'active');
  if (incomingStatus === 'active' && incomingNext > endCode) incomingStatus = 'exhausted';

  const existing = getLease(db, leaseId);
  if (existing) {
    const mergedNext = Math.min(Math.max(int(existing.next_code), incomingNext), endCode + 1);
    let mergedStatus = incomingStatus;
    if (String(existing.status) === 'revoked') mergedStatus = 'revoked';
    else if (mergedNext > endCode) mergedStatus = 'exhausted';
    else if (incomingStatus === 'exhausted' || String(existing.status) === 'exhausted') mergedStatus = 'exhausted';
    else mergedStatus = 'active';
    db.exec({
      sql: `UPDATE code_leases
            SET entity_type = ?, device_id = ?, start_code = ?, end_code = ?, next_code = ?,
                status = ?, issued_at = COALESCE(issued_at, ?), updated_at = ?
            WHERE lease_id = ?`,
      bind: [
        entityType,
        deviceId || String(existing.device_id || ''),
        startCode,
        endCode,
        mergedNext,
        mergedStatus,
        String(lease.issued_at || lease.created_at || stamp),
        String(lease.updated_at || stamp),
        leaseId,
      ],
    });
    return getLease(db, leaseId);
  }

  db.exec({
    sql: `INSERT INTO code_leases(lease_id, entity_type, device_id, start_code, end_code, next_code, status, issued_at, updated_at)
          VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
    bind: [
      leaseId,
      entityType,
      deviceId,
      startCode,
      endCode,
      incomingNext,
      incomingStatus,
      String(lease.issued_at || lease.created_at || stamp),
      String(lease.updated_at || stamp),
    ],
  });
  /* A newly issued block replaces any older active block for this entity. */
  db.exec({
    sql: `UPDATE code_leases SET status = 'exhausted', updated_at = ?
          WHERE entity_type = ? AND lease_id <> ? AND status = 'active' AND end_code < ?`,
    bind: [stamp, entityType, leaseId, startCode],
  });
  return getLease(db, leaseId);
}

/* Called inside the allocate transaction: takes the next code atomically.
 * Returns { ok:true, roll_code, lease_id, end_code } or a LEASE_EXHAUSTED error. */
export function allocateNextCode(db, entityType = DEFAULT_ENTITY_TYPE, now = new Date()) {
  const lease = getActiveLease(db, entityType);
  if (!lease) {
    return { ok: false, code: 'LEASE_EXHAUSTED', message: ERROR_MESSAGES.LEASE_EXHAUSTED };
  }
  const code = int(lease.next_code);
  const endCode = int(lease.end_code);
  if (code > endCode) {
    return { ok: false, code: 'LEASE_EXHAUSTED', message: ERROR_MESSAGES.LEASE_EXHAUSTED };
  }
  const stamp = toIso(now);
  db.exec({
    sql: `UPDATE code_leases
          SET next_code = next_code + 1,
              status = CASE WHEN next_code + 1 > end_code THEN 'exhausted' ELSE 'active' END,
              updated_at = ?
          WHERE lease_id = ? AND next_code = ? AND status = 'active'`,
    bind: [stamp, String(lease.lease_id), code],
  });
  if (db.changes() !== 1) {
    return { ok: false, code: 'LEASE_EXHAUSTED', message: ERROR_MESSAGES.LEASE_EXHAUSTED };
  }
  return { ok: true, roll_code: code, lease_id: String(lease.lease_id), end_code: endCode };
}

/* Keeps the local lease next_code monotonic after the server accepted a roll. */
export function bumpLeaseForCode(db, leaseId, rollCode, now = new Date()) {
  if (!leaseId) return null;
  const lease = getLease(db, leaseId);
  if (!lease) return null;
  const code = int(rollCode);
  if (!Number.isFinite(code)) return lease;
  const next = Math.max(int(lease.next_code), code + 1);
  const endCode = int(lease.end_code);
  let status = String(lease.status || 'active');
  if (status === 'active' && next > endCode) status = 'exhausted';
  db.exec({
    sql: 'UPDATE code_leases SET next_code = ?, status = ?, updated_at = ? WHERE lease_id = ?',
    bind: [next, status, toIso(now), String(leaseId)],
  });
  return getLease(db, leaseId);
}

export default {
  DEFAULT_ENTITY_TYPE,
  remainingOf,
  getLease,
  getActiveLease,
  listLeases,
  ensureLocalLease,
  allocateNextCode,
  bumpLeaseForCode,
};
