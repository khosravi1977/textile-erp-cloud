/* Local mirror of the server's resolveChelleFormula precedence:
 *   beam (exact chelle_id + kala_name + ham_chelle + ham_pod, latest)
 *   -> same_hambaft (same kala_name + ham_chelle + ham_pod, latest updated)
 *   -> machine_default (machine_formul default; not "configured").
 * Invalid percentages are normalized to the resolved formula.
 */
export const FORMULA_TOLERANCE = 0.001;
export const DEFAULT_TAR_PERCENT = 50;
export const DEFAULT_POD_PERCENT = 50;

const PERSIAN_DIGITS = '۰۱۲۳۴۵۶۷۸۹';
const ARABIC_DIGITS = '٠١٢٣٤٥٦٧٨٩';

export function normalizeText(value) {
  return String(value ?? '')
    .replace(/ي/g, 'ی')
    .replace(/ك/g, 'ک')
    .replace(/[۰-۹]/g, (d) => String(PERSIAN_DIGITS.indexOf(d)))
    .replace(/[٠-٩]/g, (d) => String(ARABIC_DIGITS.indexOf(d)))
    .replace(/\s+/g, ' ')
    .trim()
    .toLowerCase();
}

export function sameText(a, b) {
  return normalizeText(a) === normalizeText(b);
}

export function formulaIsValid(tar, pod) {
  const t = Number(tar);
  const p = Number(pod);
  if (!Number.isFinite(t) || !Number.isFinite(p)) return false;
  if (t < 0 || p < 0 || t > 100 || p > 100) return false;
  return Math.abs(t + p - 100) <= FORMULA_TOLERANCE;
}

export function normalizedFormula(tar, pod) {
  if (formulaIsValid(tar, pod)) return { tar_percent: Number(tar), pod_percent: Number(pod) };
  return { tar_percent: DEFAULT_TAR_PERCENT, pod_percent: DEFAULT_POD_PERCENT };
}

function safeArray(value) {
  return Array.isArray(value) ? value : [];
}

function stamp(row) {
  const t = Date.parse(row && row.updated_at ? row.updated_at : '');
  return Number.isFinite(t) ? t : 0;
}

function latestByUpdatedAt(rows) {
  let best = null;
  let bestStamp = -1;
  for (const row of rows) {
    const s = stamp(row);
    if (s > bestStamp) {
      best = row;
      bestStamp = s;
    }
  }
  return best;
}

export function resolveFormula({ chelleId, machine, kalaName, hamChelle, hamPod, chelleFormulas, machineFormulas } = {}) {
  const kalaNorm = normalizeText(kalaName);
  const podNorm = normalizeText(hamPod);
  const hamNorm = normalizeText(hamChelle);
  const id = Number(chelleId || 0);
  const rows = safeArray(chelleFormulas);

  if (id > 0 && kalaNorm) {
    const beamRows = rows.filter(
      (row) =>
        row &&
        Number(row.chelle_id) === id &&
        normalizeText(row.kala_name) === kalaNorm &&
        normalizeText(row.ham_chelle) === hamNorm &&
        normalizeText(row.ham_pod) === podNorm
    );
    const beam = latestByUpdatedAt(beamRows);
    if (beam) {
      return { ...normalizedFormula(beam.tar_percent, beam.pod_percent), source: 'beam', configured: true };
    }
  }

  if (kalaNorm) {
    const siblingRows = rows.filter(
      (row) =>
        row &&
        normalizeText(row.kala_name) === kalaNorm &&
        normalizeText(row.ham_chelle) === hamNorm &&
        normalizeText(row.ham_pod) === podNorm
    );
    const sibling = latestByUpdatedAt(siblingRows);
    if (sibling) {
      return { ...normalizedFormula(sibling.tar_percent, sibling.pod_percent), source: 'same_hambaft', configured: true };
    }
  }

  const machineNorm = normalizeText(machine);
  const def = safeArray(machineFormulas).find((row) => row && normalizeText(row.machine) === machineNorm);
  const resolved = def ? normalizedFormula(def.tar_percent, def.pod_percent) : { tar_percent: DEFAULT_TAR_PERCENT, pod_percent: DEFAULT_POD_PERCENT };
  return { ...resolved, source: 'machine_default', configured: false };
}

export function formulaSourceText(source) {
  if (source === 'beam') return 'فرمول ثبت‌شده این چله آماده است';
  if (source === 'same_hambaft') return 'فرمول قبلی همین هم‌بافت و پارچه بازیابی شد';
  if (source === 'manual') return 'درصدها توسط شما تعیین شد';
  return 'هم‌بافت یا پارچه جدید؛ درصدها را تأیید کنید';
}
