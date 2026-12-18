/* Device-local autosave for the «ثبت طاقه» form.
 *
 * Operators work offline on shared tablets/desktops and an accidental reload,
 * tab close or service-worker update must not wipe a half-typed roll. Only
 * unsent entry-form fields are stored in localStorage; rejected-roll
 * corrections intentionally keep their own source row instead of a draft.
 * Nothing here is authoritative: the local SQLite outbox remains the source
 * of truth and drafts are cleared after a successful submit or logout. */
import { normalizeMachineNumber, parseDecimalNumber } from './format.js';
import { sameText } from './formulaHelper.js';

export const DRAFT_KEY = 'offline-salon-entry-draft-v1';
export const DRAFT_FIELDS = Object.freeze([
  'machine',
  'kala_id',
  'chelle_id',
  'metr',
  'weight',
  'ham_chelle',
  'ham_pod',
  'tar_percent',
  'pod_percent',
]);

function resolveStorage(storage) {
  if (storage) return storage;
  try {
    return typeof window !== 'undefined' ? window.localStorage : null;
  } catch (err) {
    return null;
  }
}

function cleanFields(fields) {
  const out = {};
  const source = fields && typeof fields === 'object' ? fields : {};
  for (const key of DRAFT_FIELDS) {
    if (source[key] == null) continue;
    out[key] = String(source[key]);
  }
  return out;
}

export function readEntryDraft(storage) {
  const store = resolveStorage(storage);
  if (!store || typeof store.getItem !== 'function') return null;
  try {
    const raw = store.getItem(DRAFT_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw);
    if (!parsed || typeof parsed !== 'object' || !parsed.fields || typeof parsed.fields !== 'object') return null;
    const fields = cleanFields(parsed.fields);
    if (!DRAFT_FIELDS.some((key) => String(fields[key] || '').trim() !== '')) return null;
    return { fields, savedAt: String(parsed.savedAt || '') };
  } catch (err) {
    return null;
  }
}

export function writeEntryDraft(fields, storage) {
  const store = resolveStorage(storage);
  if (!store || typeof store.setItem !== 'function') return false;
  const clean = cleanFields(fields);
  const hasContent = DRAFT_FIELDS.some((key) => String(clean[key] || '').trim() !== '');
  if (!hasContent) {
    clearEntryDraft(store);
    return false;
  }
  try {
    store.setItem(DRAFT_KEY, JSON.stringify({ version: 1, savedAt: new Date().toISOString(), fields: clean }));
    return true;
  } catch (err) {
    return false;
  }
}

export function clearEntryDraft(storage) {
  const store = resolveStorage(storage);
  if (!store) return;
  try {
    if (typeof store.removeItem === 'function') store.removeItem(DRAFT_KEY);
    else if (typeof store.setItem === 'function') store.setItem(DRAFT_KEY, '');
  } catch (err) {
    /* storage may be unavailable in private mode */
  }
}

export function draftFieldsFromForm(fields = {}) {
  return cleanFields({
    machine: fields.machineInput ? fields.machineInput.value : '',
    kala_id: fields.kalaSelect ? fields.kalaSelect.value : '',
    chelle_id: fields.chelleSelect ? fields.chelleSelect.value : '',
    metr: fields.metrInput ? fields.metrInput.value : '',
    weight: fields.weightInput ? fields.weightInput.value : '',
    ham_chelle: fields.hamChelleInput ? fields.hamChelleInput.value : '',
    ham_pod: fields.podSelect ? fields.podSelect.value : '',
    tar_percent: fields.tarInput ? fields.tarInput.value : '',
    pod_percent: fields.podInput ? fields.podInput.value : '',
  });
}

/* Applies a saved draft on top of the freshly loaded reference data. Values
 * whose referenced product/beam/pod is no longer in the snapshot are cleared
 * so the operator re-selects instead of silently recording a stale choice. */
export function restoreEntryDraft({
  draft,
  fields,
  state,
  applyMachine,
  selectChelle,
  buildPodOptions,
  updateFormulaNote,
  updatePreview,
  updateStock,
  updateTagheCard,
}) {
  if (!draft || !draft.fields || !fields || !state) return false;
  const saved = draft.fields;
  const machine = normalizeMachineNumber(saved.machine || '');
  if (machine !== state.machine) applyMachine(machine);

  const productOk = state.products.some((item) => String(item.id) === String(saved.kala_id || ''));
  fields.kalaSelect.value = productOk ? String(saved.kala_id) : '';

  const chelle = state.machineChelles.find((item) => String(item.id) === String(saved.chelle_id || '')) || null;
  if (chelle) {
    selectChelle(chelle);
    if (saved.ham_chelle != null) fields.hamChelleInput.value = saved.ham_chelle;
  } else {
    state.chelle = null;
    state.chelleId = 0;
    state.shom = '';
    fields.chelleSelect.value = '';
    fields.hamChelleInput.value = '';
    buildPodOptions(state.machine, 0, null);
  }

  const podOk = state.podOptionsForChelle.some(
    (option) => option.selectable !== false && sameText(option.hambaft, saved.ham_pod || '')
  );
  fields.podSelect.value = podOk ? saved.ham_pod : '';

  if (saved.metr != null) fields.metrInput.value = saved.metr;
  if (saved.weight != null) fields.weightInput.value = saved.weight;
  const hasTar = saved.tar_percent != null && String(saved.tar_percent).trim() !== '';
  const hasPod = saved.pod_percent != null && String(saved.pod_percent).trim() !== '';
  if (hasTar) fields.tarInput.value = saved.tar_percent;
  if (hasPod) fields.podInput.value = saved.pod_percent;
  if (hasTar || hasPod) {
    const tar = parseDecimalNumber(fields.tarInput.value);
    const pod = parseDecimalNumber(fields.podInput.value);
    state.manual = true;
    state.formula = {
      tar_percent: Number.isFinite(tar) ? tar : 50,
      pod_percent: Number.isFinite(pod) ? pod : 50,
      source: 'manual',
      configured: true,
    };
  }

  if (typeof updateFormulaNote === 'function') updateFormulaNote();
  if (typeof updatePreview === 'function') updatePreview();
  if (typeof updateStock === 'function') updateStock();
  if (typeof updateTagheCard === 'function') updateTagheCard();
  return true;
}

export default {
  DRAFT_KEY,
  DRAFT_FIELDS,
  readEntryDraft,
  writeEntryDraft,
  clearEntryDraft,
  draftFieldsFromForm,
  restoreEntryDraft,
};
