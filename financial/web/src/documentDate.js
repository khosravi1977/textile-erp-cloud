import { toLatinDigits } from './persianDateInput.js';

const persianCalendar = new Intl.DateTimeFormat('en-US-u-ca-persian', {
  timeZone: 'UTC',
  year: 'numeric',
  month: 'numeric',
  day: 'numeric',
});

// Financial records store ISO dates, while operational documents use Jalali dates.
// Convert a Jalali document date before using it as an accounting date.
export function toGregorianDate(value) {
  const raw = toLatinDigits(String(value ?? '')).trim();
  if (!raw) return '';
  if (/^\d{4}-\d{2}-\d{2}/.test(raw)) return raw.slice(0, 10);
  const match = raw.match(/^(\d{4})[\/-](\d{1,2})[\/-](\d{1,2})$/);
  if (!match) return raw;
  const [jy, jm, jd] = match.slice(1).map(Number);
  if (jy < 1300 || jy > 1499 || jm < 1 || jm > 12 || jd < 1 || jd > 31) return raw;
  let timestamp = Date.UTC(jy + 621, 2, 19, 12);
  for (let offset = 0; offset < 380; offset += 1, timestamp += 86400000) {
    const parts = {};
    for (const part of persianCalendar.formatToParts(new Date(timestamp))) {
      if (part.type !== 'literal') parts[part.type] = part.value;
    }
    if (Number(parts.year) === jy && Number(parts.month) === jm && Number(parts.day) === jd) {
      return new Date(timestamp).toISOString().slice(0, 10);
    }
  }
  return raw;
}
