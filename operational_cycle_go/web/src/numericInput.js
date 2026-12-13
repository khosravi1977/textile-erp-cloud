const PERSIAN_DIGITS = '۰۱۲۳۴۵۶۷۸۹';
const ARABIC_DIGITS = '٠١٢٣٤٥٦٧٨٩';

// Native <input type="number"> silently drops Persian/Arabic-Indic digits, so a
// Persian keyboard cannot type 1833 at all and only the arrow-key spinner works.
// Numeric fields render as text and pass through here to get ASCII digits.
export function normalizeNumericInput(raw) {
  let text = String(raw ?? '');
  text = text.replace(/[۰-۹]/g, ch => String(PERSIAN_DIGITS.indexOf(ch)));
  text = text.replace(/[٠-٩]/g, ch => String(ARABIC_DIGITS.indexOf(ch)));
  text = text.replace(/٫/g, '.');
  text = text.replace(/[٬،,\s]/g, '');
  text = text.replace(/\.{2,}/g, '.');
  text = text.replace(/[^0-9.\-]/g, '');
  const negative = text.startsWith('-');
  text = text.replace(/-/g, '');
  const [whole, ...rest] = text.split('.');
  const joined = rest.length ? `${whole}.${rest.join('')}` : whole;
  return negative ? `-${joined}` : joined;
}
