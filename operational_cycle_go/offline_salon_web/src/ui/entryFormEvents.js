/* Event wiring for the «ثبت طاقه» form (split out to respect the 800-line file limit). */
import { parseDecimalNumber } from './format.js';

export function bindEntryEvents({
  form,
  machineInput,
  kalaSelect,
  chelleSelect,
  podSelect,
  hamChelleInput,
  tarInput,
  podInput,
  metrInput,
  weightInput,
  skipPrintInput,
  formulaConfirmInput,
  printDraftButton,
  cancelResubmitButton,
  state,
  handleMachineInput,
  applyFormula,
  updateStock,
  updatePreview,
  updateFormulaNote,
  updateTagheCard,
  selectChelle,
  onSubmit,
  printCurrent,
  cancelResubmit,
  persistDraft,
}) {
  function markManual(patch) {
    state.manual = true;
    state.formula = { ...state.formula, ...patch, source: 'manual', configured: true };
  }

  /* Accepts Persian/Arabic digits and decimal separators while typing. */
  function syncPercent(source, target) {
    const raw = source.value.trim();
    const value = parseDecimalNumber(raw);
    if (raw !== '' && Number.isFinite(value)) target.value = String(Math.max(0, Math.min(100, 100 - value)));
    return value;
  }

  machineInput.addEventListener('change', handleMachineInput);
  machineInput.addEventListener('blur', handleMachineInput);

  kalaSelect.addEventListener('change', () => {
    state.manual = false;
    state.autoFillDirty = true;
    applyFormula();
    updateStock();
  });

  chelleSelect.addEventListener('change', () => {
    state.autoFillDirty = true;
    const chelle = state.machineChelles.find((item) => String(item.id) === String(chelleSelect.value)) || null;
    selectChelle(chelle);
    updateTagheCard();
  });

  podSelect.addEventListener('change', () => {
    state.manual = false;
    state.autoFillDirty = true;
    applyFormula();
    updateStock();
  });

  hamChelleInput.addEventListener('input', () => {
    state.autoFillDirty = true;
    updatePreview();
  });
  hamChelleInput.addEventListener('change', () => {
    state.manual = false;
    state.autoFillDirty = true;
    applyFormula();
    updateStock();
  });

  tarInput.addEventListener('input', () => {
    state.autoFillDirty = true;
    markManual({ tar_percent: syncPercent(tarInput, podInput) });
    updateFormulaNote();
    updatePreview();
  });

  podInput.addEventListener('input', () => {
    state.autoFillDirty = true;
    markManual({ pod_percent: syncPercent(podInput, tarInput) });
    updateFormulaNote();
    updatePreview();
  });

  metrInput.addEventListener('input', updatePreview);
  weightInput.addEventListener('input', updatePreview);
  form.addEventListener('input', persistDraft);
  form.addEventListener('change', persistDraft);

  skipPrintInput.addEventListener('change', () => {
    try {
      window.localStorage.setItem('offline-salon-skip-print', skipPrintInput.checked ? '1' : '0');
    } catch (err) {
      /* preference is best-effort */
    }
  });

  formulaConfirmInput.addEventListener('change', () => {
    state.autoFillDirty = true;
    updateFormulaNote();
  });
  form.addEventListener('submit', onSubmit);
  printDraftButton.addEventListener('click', printCurrent);
  cancelResubmitButton.addEventListener('click', cancelResubmit);
}
