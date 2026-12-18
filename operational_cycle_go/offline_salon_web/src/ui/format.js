/* Formatting + pure Jalali date helpers shared by the UI views. */

const PERSIAN_DIGITS = '۰۱۲۳۴۵۶۷۸۹';
const ARABIC_DIGITS = '٠١٢٣٤٥٦٧٨٩';

/* ---------------------------------------------------------------- numbers */

export function toLatinDigits(value) {
  return String(value ?? '')
    .replace(/[۰-۹]/g, (d) => String(PERSIAN_DIGITS.indexOf(d)))
    .replace(/[٠-٩]/g, (d) => String(ARABIC_DIGITS.indexOf(d)));
}

/* Operator-friendly decimal input: Persian/Arabic digits, Arabic decimal
 * separator (٫) and thousands separator (٬) become plain ASCII. Returns NaN
 * for empty or non-numeric text so callers can validate the same way. */
export function toLatinNumberText(value) {
  return toLatinDigits(value).replace(/٫/g, '.').replace(/٬/g, '').trim();
}

export function parseDecimalNumber(value) {
  const text = toLatinNumberText(value);
  if (!text) return NaN;
  const num = Number(text);
  return Number.isFinite(num) ? num : NaN;
}

/* Mirrors normalizeMachineNumber in the main Salon app (App.jsx). */
export function normalizeMachineNumber(value) {
  const text = String(value ?? '').trim();
  if (!text) return '';
  const englishDigits = toLatinDigits(text);
  if (/^\d+(\.0+)?$/.test(englishDigits)) return String(Number.parseInt(englishDigits, 10));
  return text;
}

export function faInt(value) {
  const n = Number(value);
  if (!Number.isFinite(n)) return '۰';
  try {
    return Math.round(n).toLocaleString('fa-IR');
  } catch (err) {
    return String(Math.round(n));
  }
}

export function faKg(value) {
  const n = Number(value);
  if (!Number.isFinite(n)) return '۰';
  try {
    return n.toLocaleString('fa-IR', { maximumFractionDigits: 3 });
  } catch (err) {
    return String(n);
  }
}

/* ----------------------------------------------------------------- dates */

function div(a, b) {
  return Math.trunc(a / b);
}

function mod(a, b) {
  return a - Math.trunc(a / b) * b;
}

const JALALI_BREAKS = [-61, 9, 38, 199, 426, 686, 756, 818, 1111, 1181, 1210, 1635, 2060, 2097, 2192, 2262, 2324, 2394, 2456, 3178];

function jalCal(jy) {
  const gy = jy + 621;
  let leapJ = -14;
  let jp = JALALI_BREAKS[0];
  let jump = 0;
  let march = 0;
  if (jy < jp || jy >= JALALI_BREAKS[JALALI_BREAKS.length - 1]) throw new Error('Invalid Jalaali year ' + jy);
  for (let i = 1; i < JALALI_BREAKS.length; i += 1) {
    const jm = JALALI_BREAKS[i];
    jump = jm - jp;
    if (jy < jm) break;
    leapJ = leapJ + div(jump, 33) * 8 + div(mod(jump, 33), 4);
    jp = jm;
  }
  let n = jy - jp;
  leapJ = leapJ + div(n, 33) * 8 + div(mod(n, 33) + 3, 4);
  if (mod(jump, 33) === 4 && jump - n === 4) leapJ += 1;
  const leapG = div(gy, 4) - div((div(gy, 100) + 1) * 3, 4) - 150;
  march = 20 + leapJ - leapG;
  if (jump - n < 6) n = n - jump + div(jump + 4, 33) * 33;
  let leap = mod(mod(n + 1, 33) - 1, 4);
  if (leap === -1) leap = 4;
  return { gy, march, leap };
}

function g2d(gy, gm, gd) {
  let d = div((gy + div(gm - 8, 6) + 100100) * 1461, 4) + div(153 * mod(gm + 9, 12) + 2, 5) + gd - 34840408;
  d = d - div(div(gy + 100100 + div(gm - 8, 6), 100) * 3, 4) + 752;
  return d;
}

function d2g(jdn) {
  let j = 4 * jdn + 139361631;
  j = j + div(div(4 * jdn + 183187720, 146097) * 3, 4) * 4 - 3908;
  const i = div(mod(j, 1461), 4) * 5 + 308;
  const gd = div(mod(i, 153), 5) + 1;
  const gm = mod(div(i, 153), 12) + 1;
  const gy = div(j, 1461) - 100100 + div(8 - gm, 6);
  return { gy, gm, gd };
}

function d2j(jdn) {
  const gy = d2g(jdn).gy;
  let jy = gy - 621;
  const r = jalCal(jy);
  const jdn1f = g2d(gy, 3, r.march);
  let k = jdn - jdn1f;
  let jm;
  let jd;
  if (k >= 0) {
    if (k <= 185) {
      jm = 1 + div(k, 31);
      jd = mod(k, 31) + 1;
      return { jy, jm, jd };
    }
    k -= 186;
  } else {
    jy -= 1;
    k += 179;
    if (r.leap === 1) k += 1;
  }
  jm = 7 + div(k, 30);
  jd = mod(k, 30) + 1;
  return { jy, jm, jd };
}

/* Gregorian -> Jalali (pure, deterministic; same algorithm as jalaali-js). */
export function gregorianToJalali(gy, gm, gd) {
  return d2j(g2d(gy, gm, gd));
}

function pad2(n) {
  return String(n).padStart(2, '0');
}

/* Device-local Jalali date as YYYY/MM/DD (Latin digits, matches server regex). */
export function jalaliTodayString(date = new Date()) {
  try {
    const j = gregorianToJalali(date.getFullYear(), date.getMonth() + 1, date.getDate());
    return `${j.jy}/${pad2(j.jm)}/${pad2(j.jd)}`;
  } catch (err) {
    return '';
  }
}

export function jalaliDisplay(value) {
  const text = String(value || '').trim();
  if (!/^\d{4}\/\d{2}\/\d{2}$/.test(text)) return text || '—';
  return text.replace(/\d/g, (d) => PERSIAN_DIGITS[Number(d)]);
}

export function formatDateTimeFa(value) {
  if (!value) return '—';
  const d = value instanceof Date ? value : new Date(value);
  const t = d.getTime();
  if (!Number.isFinite(t)) return String(value);
  try {
    return d.toLocaleString('fa-IR', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' });
  } catch (err) {
    return d.toLocaleString();
  }
}

export function formatRelativeFa(value, nowMs = Date.now()) {
  if (!value) return '—';
  const t = new Date(value).getTime();
  if (!Number.isFinite(t)) return '—';
  const diff = Math.max(0, nowMs - t);
  const minutes = Math.floor(diff / 60000);
  if (minutes < 1) return 'همین حالا';
  if (minutes < 60) return `${faInt(minutes)} دقیقه پیش`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${faInt(hours)} ساعت پیش`;
  const days = Math.floor(hours / 24);
  if (days < 30) return `${faInt(days)} روز پیش`;
  return formatDateTimeFa(value);
}
