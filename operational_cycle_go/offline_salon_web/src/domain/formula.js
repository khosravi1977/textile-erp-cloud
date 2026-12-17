/* Offline mirror of the server formula resolution (main.go resolveChelleFormula).
 * Precedence: exact beam formula (chelle_id + kala + ham_chelle + ham_pod)
 *          -> same hambaft (kala + ham_chelle + ham_pod, newest updated)
 *          -> machine default (50/50 fallback). */

export const FORMULA_TOLERANCE = 0.001;

export const FORMULA_SOURCES = Object.freeze({
  BEAM: 'beam',
  SAME_HAMBAFT: 'same_hambaft',
  MACHINE_DEFAULT: 'machine_default',
  MANUAL: 'manual',
});

const ZWNJ = /\u200c/g;

export function normalizeText(value) {
  return String(value == null ? '' : value)
    .replace(ZWNJ, ' ')
    .replace(/\s+/g, ' ')
    .trim()
    .toLowerCase();
}

export function sameText(a, b) {
  return normalizeText(a) === normalizeText(b);
}

export function toPercent(value, fallback = 0) {
  const num = Number(value);
  return Number.isFinite(num) ? num : fallback;
}

export function roundPercent(value) {
  return Math.round(toPercent(value) * 1000) / 1000;
}

export function normalizePercentages(tarPercent, podPercent) {
  return {
    tarPercent: roundPercent(tarPercent),
    podPercent: roundPercent(podPercent),
  };
}

/* Non-negative and sums to 100 within the server tolerance. */
export function formulaIsValid(tarPercent, podPercent) {
  const tar = Number(tarPercent);
  const pod = Number(podPercent);
  if (!Number.isFinite(tar) || !Number.isFinite(pod)) return false;
  if (tar < 0 || pod < 0) return false;
  return Math.abs(tar + pod - 100) <= FORMULA_TOLERANCE;
}

/* Links the two inputs the way the main form does (pod = 100 - tar). */
export function linkedPercentages(tarPercent) {
  const tar = Math.min(100, Math.max(0, roundPercent(tarPercent)));
  return { tarPercent: tar, podPercent: roundPercent(100 - tar) };
}

export function manualFormula(tarPercent, podPercent) {
  const pair = normalizePercentages(tarPercent, podPercent);
  if (!formulaIsValid(pair.tarPercent, pair.podPercent)) return null;
  return { ...pair, source: FORMULA_SOURCES.MANUAL, configured: true, formulaId: null };
}

function updatedAtValue(row) {
  const raw = row && (row.updated_at || row.updatedAt);
  if (!raw) return 0;
  const parsed = Date.parse(raw);
  return Number.isFinite(parsed) ? parsed : 0;
}

function newestFirst(a, b) {
  const diff = updatedAtValue(b) - updatedAtValue(a);
  if (diff !== 0) return diff;
  return Number(b && (b.id ?? b.chelle_id) || 0) - Number(a && (a.id ?? a.chelle_id) || 0);
}

function asResolution(row, source, configured) {
  const pair = normalizePercentages(row.tar_percent ?? row.tarPercent, row.pod_percent ?? row.podPercent);
  return {
    tarPercent: pair.tarPercent,
    podPercent: pair.podPercent,
    source,
    configured,
    formulaId: row.id == null ? null : row.id,
  };
}

/* `chelleFormulas` rows use the ref_chelle_formulas shape:
 * { id, chelle_id, kala_name, ham_chelle, ham_pod, tar_percent, pod_percent, updated_at }
 * `machineFormula` is { machine, tar_percent, pod_percent } or null. */
export function resolveFormula({
  chelleFormulas = [],
  machineFormula = null,
  chelleId = 0,
  kalaName = '',
  hamChelle = '',
  hamPod = '',
} = {}) {
  const rows = Array.isArray(chelleFormulas) ? chelleFormulas.filter(Boolean) : [];
  const wantedChelle = Number(chelleId) || 0;

  const beam = rows
    .filter(
      (row) =>
        Number(row.chelle_id ?? row.chelleId) === wantedChelle &&
        sameText(row.kala_name ?? row.kalaName, kalaName) &&
        sameText(row.ham_chelle ?? row.hamChelle, hamChelle) &&
        sameText(row.ham_pod ?? row.hamPod, hamPod)
    )
    .sort(newestFirst)[0];
  if (beam) return asResolution(beam, FORMULA_SOURCES.BEAM, true);

  const same = rows
    .filter(
      (row) =>
        sameText(row.kala_name ?? row.kalaName, kalaName) &&
        sameText(row.ham_chelle ?? row.hamChelle, hamChelle) &&
        sameText(row.ham_pod ?? row.hamPod, hamPod)
    )
    .sort(newestFirst)[0];
  if (same) return asResolution(same, FORMULA_SOURCES.SAME_HAMBAFT, true);

  const machineTar = machineFormula && toPercent(machineFormula.tar_percent ?? machineFormula.tarPercent, NaN);
  const machinePod = machineFormula && toPercent(machineFormula.pod_percent ?? machineFormula.podPercent, NaN);
  if (Number.isFinite(machineTar) && Number.isFinite(machinePod)) {
    const pair = normalizePercentages(machineTar, machinePod);
    return {
      tarPercent: pair.tarPercent,
      podPercent: pair.podPercent,
      source: FORMULA_SOURCES.MACHINE_DEFAULT,
      configured: false,
      formulaId: null,
    };
  }

  return {
    tarPercent: 50,
    podPercent: 50,
    source: FORMULA_SOURCES.MACHINE_DEFAULT,
    configured: false,
    formulaId: null,
  };
}

/* True when the user must tick «درصد مصرف تار و پود را تأیید می‌کنم». */
export function needsFormulaConfirmation(resolution) {
  return !resolution || resolution.configured !== true;
}

export default {
  FORMULA_SOURCES,
  FORMULA_TOLERANCE,
  resolveFormula,
  formulaIsValid,
  normalizePercentages,
  linkedPercentages,
  manualFormula,
  needsFormulaConfirmation,
  sameText,
  normalizeText,
};
