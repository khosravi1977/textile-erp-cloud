import { describe, expect, it } from 'vitest';
import {
  REJECTION_GUIDANCE,
  DEFAULT_REJECTION_GUIDANCE,
  guidanceForRejection,
  resubmitBannerText,
} from '../src/domain/rejections.js';
import { parseDecimalNumber, toLatinNumberText } from '../src/ui/format.js';

describe('rejection guidance', () => {
  it('maps server error codes to actionable Persian guidance', () => {
    for (const code of Object.keys(REJECTION_GUIDANCE)) {
      expect(guidanceForRejection(code)).toBe(REJECTION_GUIDANCE[code]);
    }
    expect(guidanceForRejection('STOCK_INSUFFICIENT')).toContain('سرپرست');
    expect(guidanceForRejection('FORMULA_REQUIRED')).toContain('تأیید');
    expect(guidanceForRejection('UNKNOWN_CODE')).toBe(DEFAULT_REJECTION_GUIDANCE);
    expect(guidanceForRejection('')).toBe(DEFAULT_REJECTION_GUIDANCE);
  });

  it('keeps the server rejection reason and guidance in the resubmit banner', () => {
    const text = resubmitBannerText({
      rollCode: 20031,
      errorCode: 'STOCK_INSUFFICIENT',
      errorMessage: 'موجودی نخ پود کافی نیست',
    });
    expect(text).toContain('20031');
    expect(text).toContain('دلیل ردشدن: موجودی نخ پود کافی نیست');
    expect(text).toContain(REJECTION_GUIDANCE.STOCK_INSUFFICIENT);
  });

  it('still shows guidance when the server sent only an error code', () => {
    const text = resubmitBannerText({ rollCode: 0, errorCode: 'FORMULA_REQUIRED', errorMessage: '' });
    expect(text).toContain('—');
    expect(text).not.toContain('دلیل ردشدن');
    expect(text).toContain(REJECTION_GUIDANCE.FORMULA_REQUIRED);
  });
});

describe('operator decimal input parsing', () => {
  it('accepts Persian/Arabic digits and decimal separators', () => {
    expect(toLatinNumberText('۱۲۳٫۵')).toBe('123.5');
    expect(parseDecimalNumber('۱۲۳٫۵')).toBeCloseTo(123.5);
    expect(parseDecimalNumber('٤٢')).toBe(42);
    expect(parseDecimalNumber(' ۱٬۲۵۰٫۷۵ ')).toBeCloseTo(1250.75);
    expect(parseDecimalNumber('60')).toBe(60);
  });

  it('returns NaN for empty or non-numeric text so validation can reject it', () => {
    expect(Number.isNaN(parseDecimalNumber(''))).toBe(true);
    expect(Number.isNaN(parseDecimalNumber('   '))).toBe(true);
    expect(Number.isNaN(parseDecimalNumber('۱۲abc'))).toBe(true);
  });
});
