/* Local rolls table accessors (the human-readable mirror of the outbox). */

import { OUTBOX_FILTERS, OUTBOX_STATUS } from '../domain/outboxState.js';

function toIso(now) {
  const date = now instanceof Date ? now : new Date(now);
  return Number.isFinite(date.getTime()) ? date.toISOString() : new Date().toISOString();
}

export function insertRoll(db, row = {}) {
  db.exec({
    sql: `INSERT INTO rolls(roll_code, client_uuid, entity_type, lease_id, machine, kala_id, kala, metr, weight,
            ham_pod, ham_chelle, shom_chelle, chelle_id, tar_percent, pod_percent, tarikh, captured_at, created_by,
            status, server_id, error_code, error_message, synced_at, updated_at)
          VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
    bind: [
      Number(row.roll_code),
      String(row.client_uuid),
      String(row.entity_type || 'production_roll'),
      row.lease_id || null,
      row.machine == null ? null : String(row.machine),
      row.kala_id == null ? null : Number(row.kala_id),
      row.kala == null ? null : String(row.kala),
      row.metr == null ? null : Number(row.metr),
      row.weight == null ? null : Number(row.weight),
      row.ham_pod == null ? null : String(row.ham_pod),
      row.ham_chelle == null ? null : String(row.ham_chelle),
      row.shom_chelle == null ? null : String(row.shom_chelle),
      row.chelle_id == null ? null : Number(row.chelle_id),
      row.tar_percent == null ? null : Number(row.tar_percent),
      row.pod_percent == null ? null : Number(row.pod_percent),
      row.tarikh == null ? '' : String(row.tarikh),
      String(row.captured_at || toIso(new Date())),
      row.created_by || null,
      String(row.status || OUTBOX_STATUS.PENDING),
      row.server_id == null ? null : Number(row.server_id),
      row.error_code || null,
      row.error_message || null,
      row.synced_at || null,
      String(row.updated_at || toIso(new Date())),
    ],
  });
  return db.selectObject('SELECT * FROM rolls WHERE roll_code = ?', [Number(row.roll_code)]) || null;
}

export function getRollByCode(db, rollCode) {
  const code = Number(rollCode);
  if (!Number.isFinite(code)) return null;
  return db.selectObject('SELECT * FROM rolls WHERE roll_code = ?', [code]) || null;
}

export function getRollByUuid(db, clientUuid) {
  return db.selectObject('SELECT * FROM rolls WHERE client_uuid = ?', [String(clientUuid || '')]) || null;
}

export function listRolls(db, filter = OUTBOX_FILTERS.ALL) {
  switch (filter) {
    case OUTBOX_FILTERS.PENDING:
      return db.selectObjects("SELECT * FROM rolls WHERE status IN ('pending','sending') ORDER BY roll_code DESC");
    case OUTBOX_FILTERS.SYNCED:
      return db.selectObjects("SELECT * FROM rolls WHERE status = 'synced' ORDER BY roll_code DESC");
    case OUTBOX_FILTERS.REJECTED:
      return db.selectObjects("SELECT * FROM rolls WHERE status = 'rejected' ORDER BY roll_code DESC");
    default:
      return db.selectObjects('SELECT * FROM rolls ORDER BY roll_code DESC');
  }
}

export function updateRollStatus(db, clientUuid, status, patch = {}, now = new Date()) {
  const sets = ['status = ?', 'updated_at = ?'];
  const bind = [String(status), toIso(now)];
  if (patch.serverId !== undefined) {
    sets.push('server_id = ?');
    bind.push(patch.serverId == null ? null : Number(patch.serverId));
  }
  if (patch.errorCode !== undefined) {
    sets.push('error_code = ?');
    bind.push(patch.errorCode == null ? null : String(patch.errorCode));
  }
  if (patch.errorMessage !== undefined) {
    sets.push('error_message = ?');
    bind.push(patch.errorMessage == null ? null : String(patch.errorMessage));
  }
  if (patch.syncedAt !== undefined) {
    sets.push('synced_at = ?');
    bind.push(patch.syncedAt == null ? null : String(patch.syncedAt));
  }
  bind.push(String(clientUuid));
  db.exec({ sql: `UPDATE rolls SET ${sets.join(', ')} WHERE client_uuid = ?`, bind });
  return getRollByUuid(db, clientUuid);
}

export default { insertRoll, getRollByCode, getRollByUuid, listRolls, updateRollStatus };
