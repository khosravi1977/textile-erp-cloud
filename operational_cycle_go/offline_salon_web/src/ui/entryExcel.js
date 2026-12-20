/* Adapter that places one parsed xlsx row into the «ثبت طاقه» form through the
 * normal machine logic (so product/beam/weft/percentages auto-select) and
 * persists the draft. It never submits. Kept out of entryForm.js for the
 * 800-line file-size guard. */
import { fmtNumber } from '../domain/xlsx.js';
import { normalizeMachineNumber } from './format.js';

export function applyExcelRowToEntry(deps, row, opts = {}) {
  const { state, clearError, applyMachine, refreshRefs, metrInput, weightInput, updatePreview, persistDraft } = deps;
  if (!row || typeof row !== 'object') return { ok: false, reason: 'invalid' };
  if (state.resubmit) return { ok: false, reason: 'resubmit' };
  if (state.busy && !opts.allowBusy) return { ok: false, reason: 'busy' };

  const machineNum = Number(row.machine);
  const metr = Number(row.metr);
  const weight = Number(row.weight);
  const machineOk = Number.isFinite(machineNum) && machineNum >= 0 && Math.floor(machineNum) === machineNum;
  if (!machineOk || !Number.isFinite(metr) || metr <= 0 || !Number.isFinite(weight) || weight <= 0) {
    return { ok: false, reason: 'invalid' };
  }

  clearError();
  applyMachine(normalizeMachineNumber(fmtNumber(machineNum)));
  if (opts.refreshRefs !== false && typeof refreshRefs === 'function') refreshRefs();
  metrInput.value = fmtNumber(metr);
  weightInput.value = fmtNumber(weight);
  updatePreview();
  persistDraft();
  const knownMachine = state.machineChelles.length > 0 ||
    (Array.isArray(state.machines) && state.machines.some((record) => String(record.machine) === state.machine));
  return { ok: true, machine: state.machine, knownMachine };
}
