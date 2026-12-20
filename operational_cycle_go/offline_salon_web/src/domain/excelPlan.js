/* Pure roll-code planning helpers shared by the «ورود از اکسل» view and the
 * bulk «ثبت گروهی» flow. Kept free of DOM/DB imports so they stay unit-testable. */

/** Active lease -> the next roll code, or null when unknown / exhausted. */
export function nextCodeFromLease(lease) {
  if (!lease) return null;
  const next = Number(lease.next_code);
  const end = Number(lease.end_code);
  if (!Number.isFinite(next) || !Number.isFinite(end) || next <= 0 || next > end) return null;
  return next;
}

/** Index of the first non-duplicate row matching `nextCode`, or -1. */
export function findTargetIndex(rows, nextCode) {
  if (!Array.isArray(rows) || nextCode == null) return -1;
  return rows.findIndex((row) => row && !row.duplicate && Number(row.code) === Number(nextCode));
}

export function rowIsInvalid(row) {
  const issues = (row && row.issues) || {};
  return Boolean(issues.metr || issues.machine || issues.weight);
}

/* Which contiguous rows (starting exactly at the next lease code) can be
 * registered as a batch without ever assigning an Excel row to a different
 * roll code. Stops at the first gap / invalid row / lease end. */
export function planBulkRows(rows, lease) {
  const list = Array.isArray(rows) ? rows : [];
  if (!list.length) return { ok: false, reason: 'no-rows', next: null, end: null, rows: [], blocked: null };
  const next = nextCodeFromLease(lease);
  if (next == null) return { ok: false, reason: 'no-lease', next: null, end: null, rows: [], blocked: null };
  const end = Number(lease.end_code);
  const eligible = [];
  let blocked = null;
  for (let code = next; code <= end; code += 1) {
    const index = findTargetIndex(list, code);
    if (index < 0) {
      blocked = { code, reason: 'missing' };
      break;
    }
    const row = list[index];
    if (rowIsInvalid(row)) {
      blocked = { code, reason: 'invalid', excelRow: row.excelRow, row };
      break;
    }
    eligible.push(row);
  }
  return {
    ok: true,
    next,
    end,
    rows: eligible,
    firstCode: eligible.length ? Number(eligible[0].code) : null,
    lastCode: eligible.length ? Number(eligible[eligible.length - 1].code) : null,
    blocked,
  };
}
