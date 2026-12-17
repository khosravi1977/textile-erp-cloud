/* Pre-enqueue validation. Messages are identical to the main salon form /
 * server handler so operators see the same wording online and offline. */

import { formulaIsValid } from './formula.js';

export const VALIDATION_MESSAGES = Object.freeze({
  REQUIRED: 'اطلاعات تولید کامل نیست',
  SUM: 'جمع درصد تار و پود باید دقیقاً ۱۰۰ باشد',
  POSITIVE: 'برای ثبت طاقه، درصد مصرف تار و پود هر دو باید بیشتر از صفر باشند',
  FORMULA_REQUIRED: 'هم‌بافت یا پارچه جدید است؛ درصد مصرف تار و پود را تأیید کنید',
  METR: 'متراژ باید بیشتر از صفر باشد',
  WEIGHT: 'وزن باید بیشتر از صفر باشد',
});

function fail(code, message) {
  return { ok: false, code, message };
}

export function isBlank(value) {
  return String(value == null ? '' : value).trim() === '';
}

export function toPositiveNumber(value) {
  const num = Number(value);
  return Number.isFinite(num) ? num : NaN;
}

export function validatePercentages(tarPercent, podPercent) {
  const tar = Number(tarPercent);
  const pod = Number(podPercent);
  if (!Number.isFinite(tar) || !Number.isFinite(pod) || !formulaIsValid(tar, pod)) {
    return fail('VALIDATION_FAILED', VALIDATION_MESSAGES.SUM);
  }
  if (tar <= 0 || pod <= 0) {
    return fail('VALIDATION_FAILED', VALIDATION_MESSAGES.POSITIVE);
  }
  return { ok: true };
}

/* `draft` uses either snake_case (payload shape) or camelCase (form shape). */
export function validateRollDraft(draft = {}) {
  const machine = String(draft.machine == null ? '' : draft.machine).trim();
  const kalaId = Number(draft.kala_id ?? draft.kalaId);
  const metr = toPositiveNumber(draft.metr);
  const weight = toPositiveNumber(draft.weight);
  const hamPod = String(draft.ham_pod ?? draft.hamPod ?? '').trim();
  const hamChelle = String(draft.ham_chelle ?? draft.hamChelle ?? '').trim();
  const shomChelle = String(draft.shom_chelle ?? draft.shomChelle ?? '').trim();

  if (
    !machine ||
    !Number.isFinite(kalaId) ||
    kalaId <= 0 ||
    !Number.isFinite(metr) ||
    metr <= 0 ||
    !Number.isFinite(weight) ||
    weight <= 0 ||
    !hamPod ||
    !hamChelle ||
    !shomChelle
  ) {
    return fail('VALIDATION_FAILED', VALIDATION_MESSAGES.REQUIRED);
  }

  const percentages = validatePercentages(
    draft.tar_percent ?? draft.tarPercent,
    draft.pod_percent ?? draft.podPercent
  );
  if (!percentages.ok) return percentages;

  return { ok: true };
}

/* Formula confirmation gate: unknown hambaft/fabric needs an explicit tick. */
export function validateFormulaConfirmation({ configured, confirmed } = {}) {
  if (configured === true) return { ok: true };
  if (confirmed === true) return { ok: true };
  return fail('FORMULA_REQUIRED', VALIDATION_MESSAGES.FORMULA_REQUIRED);
}

export default {
  VALIDATION_MESSAGES,
  validateRollDraft,
  validatePercentages,
  validateFormulaConfirmation,
  isBlank,
};
