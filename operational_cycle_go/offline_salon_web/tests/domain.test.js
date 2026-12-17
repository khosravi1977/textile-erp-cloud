import { describe, expect, it } from 'vitest';
import {
  OUTBOX_STATUS,
  applyResults,
  claimRows,
  createOutboxRow,
  resubmitRow,
} from '../src/domain/outboxState.js';
import { validateFormulaConfirmation, validateRollDraft } from '../src/domain/validation.js';

describe('offline roll validation', () => {
  it('accepts a complete roll with valid percentages', () => {
    expect(validateRollDraft({
      machine: '5', kala_id: 12, metr: 100, weight: 41.12,
      ham_pod: 'پود', ham_chelle: 'چله', shom_chelle: '20028',
      tar_percent: 50, pod_percent: 50,
    })).toEqual({ ok: true });
  });

  it('rejects missing fields and invalid percentage sums', () => {
    expect(validateRollDraft({ machine: '5' }).ok).toBe(false);
    expect(validateRollDraft({
      machine: '5', kala_id: 12, metr: 100, weight: 41,
      ham_pod: 'پود', ham_chelle: 'چله', shom_chelle: '1',
      tar_percent: 60, pod_percent: 60,
    }).code).toBe('VALIDATION_FAILED');
  });

  it('requires confirmation for an unknown formula', () => {
    expect(validateFormulaConfirmation({ configured: false, confirmed: false }).code).toBe('FORMULA_REQUIRED');
    expect(validateFormulaConfirmation({ configured: false, confirmed: true })).toEqual({ ok: true });
  });
});

describe('offline outbox state machine', () => {
  it('claims only pending rows and applies per-record outcomes', () => {
    const rows = [
      createOutboxRow({ id: 1, client_uuid: 'a', status: OUTBOX_STATUS.PENDING }),
      createOutboxRow({ id: 2, client_uuid: 'b', status: OUTBOX_STATUS.PENDING }),
    ];
    const claimed = claimRows(rows, [1], '2026-01-01T00:00:00.000Z');
    expect(claimed[0].status).toBe(OUTBOX_STATUS.SENDING);
    expect(claimed[1].status).toBe(OUTBOX_STATUS.PENDING);
    const applied = applyResults(claimed, [{ client_uuid: 'a', status: 'synced', server_id: 55 }], '2026-01-01T00:00:01.000Z');
    expect(applied.rows[0].status).toBe(OUTBOX_STATUS.SYNCED);
    expect(applied.rows[1].status).toBe(OUTBOX_STATUS.PENDING);
    expect(applied.summary.unmatched).toBe(0);
  });

  it('preserves identity while resubmitting a rejected row', () => {
    const oldRow = createOutboxRow({ id: 7, client_uuid: 'old', status: OUTBOX_STATUS.REJECTED, roll_code: 42 });
    const result = resubmitRow(oldRow, { client_uuid: 'new', payload_json: '{"fixed":true}', payload_hash: 'hash' }, '2026-01-01T00:00:00.000Z');
    expect(result.ok).toBe(true);
    expect(result.oldRow.superseded_by).toBe('new');
    expect(result.newRow.resubmit_of).toBe('old');
    expect(result.newRow.roll_code).toBe(42);
    expect(result.newRow.status).toBe(OUTBOX_STATUS.PENDING);
  });
});
