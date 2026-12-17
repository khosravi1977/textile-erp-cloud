/* Pure outbox state machine.
 *
 * The DB worker persists these transitions with SQL, but the rules live here so
 * they are unit-testable without a browser or sqlite. Rows use the snake_case
 * shape of the `outbox` / `rolls` tables. */

export const OUTBOX_STATUS = Object.freeze({
  PENDING: 'pending',
  SENDING: 'sending',
  SYNCED: 'synced',
  REJECTED: 'rejected',
});

export const ARCHIVED = 'archived';

export const OUTBOX_FILTERS = Object.freeze({
  ALL: 'all',
  PENDING: 'pending',
  SYNCED: 'synced',
  REJECTED: 'rejected',
});

export function nowIso(now = new Date()) {
  const date = now instanceof Date ? now : new Date(now);
  return Number.isFinite(date.getTime()) ? date.toISOString() : new Date().toISOString();
}

export function createOutboxRow(input = {}, now = new Date()) {
  const stamp = nowIso(now);
  return {
    id: input.id == null ? null : Number(input.id),
    client_uuid: String(input.clientUuid || input.client_uuid || ''),
    entity_type: String(input.entityType || input.entity_type || 'production_roll'),
    roll_code: input.rollCode == null && input.roll_code == null ? null : Number(input.rollCode ?? input.roll_code),
    lease_id: input.leaseId || input.lease_id || null,
    payload_json: String(input.payloadJson || input.payload_json || '{}'),
    payload_hash: String(input.payloadHash || input.payload_hash || ''),
    status: String(input.status || OUTBOX_STATUS.PENDING),
    attempts: Number(input.attempts || 0),
    last_error: input.lastError ?? input.last_error ?? null,
    error_code: input.errorCode ?? input.error_code ?? null,
    error_message: input.errorMessage ?? input.error_message ?? null,
    server_id: input.serverId == null && input.server_id == null ? null : Number(input.serverId ?? input.server_id),
    resubmit_of: input.resubmitOf || input.resubmit_of || null,
    superseded_by: input.supersededBy || input.superseded_by || null,
    created_at: input.createdAt || input.created_at || stamp,
    updated_at: input.updatedAt || input.updated_at || stamp,
    synced_at: input.syncedAt || input.synced_at || null,
  };
}

export function createRollRow(input = {}, now = new Date()) {
  const stamp = nowIso(now);
  return {
    roll_code: Number(input.rollCode ?? input.roll_code ?? 0),
    client_uuid: String(input.clientUuid || input.client_uuid || ''),
    entity_type: String(input.entityType || input.entity_type || 'production_roll'),
    lease_id: input.leaseId || input.lease_id || null,
    machine: input.machine == null ? null : String(input.machine),
    kala_id: input.kalaId == null && input.kala_id == null ? null : Number(input.kalaId ?? input.kala_id),
    kala: input.kala == null ? null : String(input.kala),
    metr: input.metr == null ? null : Number(input.metr),
    weight: input.weight == null ? null : Number(input.weight),
    ham_pod: input.hamPod ?? input.ham_pod ?? null,
    ham_chelle: input.hamChelle ?? input.ham_chelle ?? null,
    shom_chelle: input.shomChelle ?? input.shom_chelle ?? null,
    chelle_id: input.chelleId == null && input.chelle_id == null ? null : Number(input.chelleId ?? input.chelle_id),
    tar_percent: input.tarPercent == null && input.tar_percent == null ? null : Number(input.tarPercent ?? input.tar_percent),
    pod_percent: input.podPercent == null && input.pod_percent == null ? null : Number(input.podPercent ?? input.pod_percent),
    tarikh: input.tarikh || '',
    captured_at: input.capturedAt || input.captured_at || stamp,
    created_by: input.createdBy || input.created_by || null,
    status: String(input.status || OUTBOX_STATUS.PENDING),
    server_id: input.serverId == null && input.server_id == null ? null : Number(input.serverId ?? input.server_id),
    error_code: input.errorCode ?? input.error_code ?? null,
    error_message: input.errorMessage ?? input.error_message ?? null,
    synced_at: input.syncedAt || input.synced_at || null,
    updated_at: input.updatedAt || input.updated_at || stamp,
  };
}

function withStatus(row, status, now) {
  return { ...row, status, updated_at: nowIso(now) };
}

/* pending -> sending for the claimed ids. */
export function claimRows(rows, ids, now = new Date()) {
  const wanted = new Set((ids || []).map((id) => Number(id)));
  return (rows || []).map((row) =>
    wanted.has(Number(row.id)) && row.status === OUTBOX_STATUS.PENDING ? withStatus(row, OUTBOX_STATUS.SENDING, now) : row
  );
}

/* Applies one server result to one outbox row. */
export function applyResult(row, result, now = new Date()) {
  if (!row || !result) return row;
  const stamp = nowIso(now);
  if (result.status === OUTBOX_STATUS.SYNCED) {
    return {
      ...row,
      status: OUTBOX_STATUS.SYNCED,
      server_id: result.server_id == null ? null : Number(result.server_id),
      error_code: null,
      error_message: null,
      last_error: null,
      synced_at: stamp,
      updated_at: stamp,
    };
  }
  if (result.status === OUTBOX_STATUS.REJECTED) {
    return {
      ...row,
      status: OUTBOX_STATUS.REJECTED,
      error_code: result.error_code || 'VALIDATION_FAILED',
      error_message: result.error_message || null,
      last_error: result.error_message || null,
      updated_at: stamp,
    };
  }
  return row;
}

/* Applies a full response. Rows that were claimed (sending) but have no result
 * go back to pending so the next run retries them. */
export function applyResults(rows, results, now = new Date()) {
  const byUuid = new Map();
  for (const result of results || []) {
    if (result && result.client_uuid) byUuid.set(String(result.client_uuid), result);
  }
  const summary = { synced: 0, rejected: 0, pending: 0, unmatched: 0 };
  const next = (rows || []).map((row) => {
    if (!row || row.status !== OUTBOX_STATUS.SENDING) return row;
    const result = byUuid.get(String(row.client_uuid));
    if (!result) {
      summary.unmatched += 1;
      summary.pending += 1;
      return {
        ...row,
        status: OUTBOX_STATUS.PENDING,
        attempts: Number(row.attempts || 0) + 1,
        updated_at: nowIso(now),
      };
    }
    const updated = applyResult(row, result, now);
    if (updated.status === OUTBOX_STATUS.SYNCED) summary.synced += 1;
    else if (updated.status === OUTBOX_STATUS.REJECTED) summary.rejected += 1;
    else summary.pending += 1;
    return updated;
  });
  return { rows: next, summary };
}

/* sending -> pending after a transport/5xx/auth failure. */
export function revertRows(rows, ids, errorText, now = new Date()) {
  const wanted = ids == null ? null : new Set((ids || []).map((id) => Number(id)));
  return (rows || []).map((row) => {
    if (!row || row.status !== OUTBOX_STATUS.SENDING) return row;
    if (wanted && !wanted.has(Number(row.id))) return row;
    return {
      ...row,
      status: OUTBOX_STATUS.PENDING,
      attempts: Number(row.attempts || 0) + 1,
      last_error: errorText || null,
      updated_at: nowIso(now),
    };
  });
}

/* Crash recovery: any lingering sending row goes back to pending. */
export function recoverStaleRows(rows, now = new Date()) {
  return (rows || []).map((row) =>
    row && row.status === OUTBOX_STATUS.SENDING ? withStatus(row, OUTBOX_STATUS.PENDING, now) : row
  );
}

/* Rejected row -> corrected resubmission. Keeps the reserved roll code and the
 * lease, allocates a new client_uuid and marks the old row superseded. */
export function resubmitRow(oldRow, input = {}, now = new Date()) {
  if (!oldRow) return { ok: false, code: 'NOT_REJECTED', message: 'رکورد یافت نشد' };
  if (oldRow.status === OUTBOX_STATUS.SYNCED) {
    return { ok: false, code: 'ALREADY_SYNCED', message: 'این طاقه قبلاً در سرور ثبت شده است' };
  }
  if (oldRow.status !== OUTBOX_STATUS.REJECTED) {
    return { ok: false, code: 'NOT_REJECTED', message: 'این رکورد در وضعیت ردشده نیست' };
  }
  const clientUuid = String(input.clientUuid || input.client_uuid || '');
  if (!clientUuid) return { ok: false, code: 'VALIDATION_FAILED', message: 'شناسه ارسال جدید مشخص نیست' };
  const stamp = nowIso(now);
  const newRow = {
    ...oldRow,
    id: null,
    client_uuid: clientUuid,
    payload_json: String(input.payloadJson || input.payload_json || oldRow.payload_json),
    payload_hash: String(input.payloadHash || input.payload_hash || oldRow.payload_hash),
    status: OUTBOX_STATUS.PENDING,
    attempts: 0,
    last_error: null,
    error_code: null,
    error_message: null,
    server_id: null,
    resubmit_of: oldRow.client_uuid,
    superseded_by: null,
    created_at: stamp,
    updated_at: stamp,
    synced_at: null,
  };
  const superseded = { ...oldRow, superseded_by: clientUuid, updated_at: stamp };
  return { ok: true, oldRow: superseded, newRow };
}

export function archiveRow(row, now = new Date()) {
  if (!row) return row;
  return { ...row, superseded_by: ARCHIVED, updated_at: nowIso(now) };
}

export function isVisibleRejection(row) {
  return Boolean(row && row.status === OUTBOX_STATUS.REJECTED && !row.superseded_by);
}

export function filterRows(rows, filter = OUTBOX_FILTERS.ALL) {
  const list = Array.isArray(rows) ? rows : [];
  switch (filter) {
    case OUTBOX_FILTERS.PENDING:
      return list.filter((row) => row.status === OUTBOX_STATUS.PENDING || row.status === OUTBOX_STATUS.SENDING);
    case OUTBOX_FILTERS.SYNCED:
      return list.filter((row) => row.status === OUTBOX_STATUS.SYNCED);
    case OUTBOX_FILTERS.REJECTED:
      return list.filter((row) => row.status === OUTBOX_STATUS.REJECTED);
    default:
      return list;
  }
}

export function countsOf(rows) {
  const counts = { pending: 0, sending: 0, synced: 0, rejected: 0, total: 0 };
  for (const row of Array.isArray(rows) ? rows : []) {
    if (!row) continue;
    counts.total += 1;
    if (Object.prototype.hasOwnProperty.call(counts, row.status)) counts[row.status] += 1;
  }
  return counts;
}

export default {
  OUTBOX_STATUS,
  ARCHIVED,
  OUTBOX_FILTERS,
  createOutboxRow,
  createRollRow,
  claimRows,
  applyResult,
  applyResults,
  revertRows,
  recoverStaleRows,
  resubmitRow,
  archiveRow,
  isVisibleRejection,
  filterRows,
  countsOf,
};
