/* «ثبت گروهی» bulk registration for the Excel import tab.
 *
 * Walks the Excel rows that match consecutive lease codes starting at the
 * fresh `next_code` and enqueues each one through the exact same pipeline as
 * a manual «ثبت طاقه» (normal machine logic -> validation -> allocate code +
 * outbox). It stops at the first row that is missing, invalid, needs manual
 * formula confirmation, has incomplete reference data, or cannot be
 * allocated — never renumbers a row to a different code and never submits
 * online directly. Labels are not printed here; «صف ارسال» reprints them. */
import { buildEntryPayload, validateEntryValues } from './entryFormParts.js';
import { jalaliTodayString } from './format.js';
import { findTargetIndex, nextCodeFromLease, rowIsInvalid } from '../domain/excelPlan.js';

function stop(reason, extra = {}) {
  return { reason, ...extra };
}

export async function bulkSubmitExcelRowsToEntry(deps, rows) {
  const { state, db, ctx, applyRow, readForm, isConfigured, reset } = deps;
  const list = Array.isArray(rows) ? rows : [];
  const empty = (reason, extra = {}) => ({
    ok: false,
    submitted: [],
    submittedCount: 0,
    requested: list.length,
    stopped: stop(reason, extra),
  });

  if (!state || typeof applyRow !== 'function' || typeof readForm !== 'function' || !db) return empty('unavailable');
  if (state.resubmit) return empty('resubmit');
  if (state.busy) return empty('busy');
  if (!list.length) return empty('no-rows');

  state.busy = true;
  const submitted = [];
  let touched = false;
  let stopped = null;
  try {
    while (!stopped) {
      let lease = null;
      try {
        lease = await db.getActiveLease('production_roll');
      } catch (err) {
        stopped = stop('error', { message: (err && err.message) || '' });
        break;
      }
      const expected = nextCodeFromLease(lease);
      if (expected == null) {
        if (submitted.length) stopped = stop('lease-exhausted');
        else stopped = stop('no-lease');
        break;
      }
      const index = findTargetIndex(list, expected);
      if (index < 0) {
        stopped = stop('missing', { code: expected });
        break;
      }
      const row = list[index];
      if (rowIsInvalid(row)) {
        stopped = stop('invalid', { code: expected, excelRow: row.excelRow, row });
        break;
      }

      /* Start every row from a clean form so no selection (product/pod/beam)
       * leaks from the previous row, then place the row via the same machine
       * logic the operator would use. */
      reset();
      touched = true;
      const applied = applyRow(row, { refreshRefs: false, allowBusy: true });
      if (!applied || !applied.ok) {
        stopped = stop((applied && applied.reason) || 'error', { code: expected, excelRow: row.excelRow, row });
        break;
      }

      const values = readForm();
      const configured = isConfigured();
      const validation = validateEntryValues(values, { configured, confirmed: false });
      if (!validation.ok) {
        const fields = Array.isArray(validation.fields) ? validation.fields : [];
        const reason = fields.includes('formula_confirmed') ? 'formula' : 'incomplete';
        stopped = stop(reason, { code: expected, excelRow: row.excelRow, row, message: validation.message, fields });
        break;
      }

      const payload = buildEntryPayload(values, {
        resubmit: false,
        manual: Boolean(state.manual),
        formulaSource: state.formula && state.formula.source,
        configured,
        confirmed: false,
        tarikh: jalaliTodayString(),
      });

      let result;
      try {
        result = await db.allocateCodeAndEnqueue(payload, expected);
      } catch (err) {
        const reason = err && err.code === 'LEASE_EXHAUSTED' ? 'lease-exhausted' : 'error';
        stopped = stop(reason, { code: expected, excelRow: row.excelRow, row, message: (err && err.message) || '' });
        break;
      }
      if (!result || result.ok === false) {
        const code = result && result.code;
        const reason = code === 'STOCK_INSUFFICIENT' || code === 'CHELLE_MISMATCH'
          ? 'stock'
          : code === 'LEASE_EXHAUSTED'
          ? 'lease-exhausted'
          : code === 'LEASE_CHANGED'
            ? 'lease-changed'
            : 'error';
        stopped = stop(reason, {
          code: expected,
          excelRow: row.excelRow,
          row,
          message: (result && (result.message || result.error)) || '',
        });
        break;
      }
      if (Number(result.roll_code) !== expected) {
        /* Defensive: never continue if the allocated code did not match the row. */
        stopped = stop('lease-changed', { code: expected, excelRow: row.excelRow, row, allocated: Number(result.roll_code) });
        break;
      }
      submitted.push({
        code: expected,
        excelRow: row.excelRow,
        rollCode: Number(result.roll_code),
        machine: row.machine,
        metr: row.metr,
        weight: row.weight,
      });
    }
  } finally {
    state.busy = false;
    /* Only touch the operator's form when a batch row was actually placed;
     * an early stop (no lease, first row missing/invalid) leaves the draft. */
    if (submitted.length || touched) {
      try {
        reset();
      } catch (err) {
        /* form reset is best-effort */
      }
    }
    try {
      if (typeof deps.refresh === 'function') await deps.refresh();
    } catch (err) {
      /* refresh is best-effort */
    }
  }

  const count = submitted.length;
  if (count > 0 && ctx && typeof ctx.refreshShell === 'function') {
    try {
      ctx.refreshShell();
    } catch (err) {
      /* ignore */
    }
  }
  if (count > 0 && ctx && typeof ctx.requestSync === 'function' &&
      (typeof navigator === 'undefined' || navigator.onLine !== false)) {
    try {
      ctx.requestSync('enqueue');
    } catch (err) {
      /* sync retries automatically */
    }
  }
  if (stopped && (stopped.reason === 'lease-exhausted' || stopped.reason === 'no-lease') &&
      ctx && typeof ctx.requestSync === 'function' &&
      (typeof navigator === 'undefined' || navigator.onLine !== false)) {
    try {
      ctx.requestSync('lease');
    } catch (err) {
      /* a fresh lease will be requested again on the next online sync */
    }
  }
  return {
    /* Natural end of the consecutive run is either the file running out of
     * the next code or the reserved lease running out after at least one row. */
    ok: count > 0 && (!stopped || stopped.reason === 'lease-exhausted' || stopped.reason === 'missing'),
    submitted,
    submittedCount: count,
    requested: list.length,
    stopped,
  };
}
