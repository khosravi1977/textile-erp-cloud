/* Server rejection codes -> plain-Persian operator guidance shared by the
 * rejected-roll review list, the queue cards and the resubmit entry form. */

export const REJECTION_GUIDANCE = Object.freeze({
  STOCK_INSUFFICIENT: 'موجودی را با سرپرست بررسی کنید؛ سپس وزن/متراژ یا چله را اصلاح و دوباره ارسال کنید.',
  STALE_REFERENCE: 'چله یا هم‌بافت روی سرور تغییر کرده است؛ اطلاعات مرجع را به‌روزرسانی کنید و فیلدها را اصلاح کنید.',
  DUPLICATE_CODE: 'این کد طاقه روی سرور ثبت شده است؛ ارسال مجدد لازم نیست. با سرپرست هماهنگ کنید.',
  CODE_NOT_LEASED: 'کد طاقه برای این دستگاه معتبر نیست؛ با پشتیبانی فناوری اطلاعات تماس بگیرید.',
  CODE_LEASE_REVOKED: 'بازه کد این دستگاه لغو شده است؛ با پشتیبانی فناوری اطلاعات تماس بگیرید.',
  LEASE_OWNER_MISMATCH: 'این طاقه با کاربر دیگری ثبت شده است؛ با همان کاربر وارد شوید و همگام‌سازی کنید.',
  FORMULA_REQUIRED: 'درصد مصرف تار و پود را بازبینی و تأیید کنید، سپس دوباره ارسال کنید.',
  FORMULA_STALE: 'فرمول این چله روی سرور تغییر کرده است؛ درصدها را بازبینی و دوباره ارسال کنید.',
  IDEMPOTENCY_KEY_REUSED: 'اطلاعات این رکورد تغییر کرده است؛ آن را اصلاح و با شناسه جدید ارسال کنید.',
  VALIDATION_FAILED: 'اطلاعات فرم کامل یا معتبر نیست؛ فیلدهای ناقص را اصلاح کنید.',
  UNSUPPORTED_ENTITY: 'این نوع رکورد در نسخه فعلی پشتیبانی نمی‌شود؛ با پشتیبانی تماس بگیرید.',
});

export const DEFAULT_REJECTION_GUIDANCE = 'اطلاعات را اصلاح کنید و دوباره ارسال کنید؛ در صورت تکرار با سرپرست تماس بگیرید.';

export function guidanceForRejection(errorCode) {
  return REJECTION_GUIDANCE[String(errorCode || '')] || DEFAULT_REJECTION_GUIDANCE;
}

/* Banner text shown while editing a rejected roll in the entry form. Keeps
 * the server reason and actionable guidance visible during the fix. */
export function resubmitBannerText(item = {}) {
  const code = item.rollCode != null && item.rollCode !== '' ? String(item.rollCode) : '—';
  const reason = String(item.errorMessage || '').trim();
  const guidance = guidanceForRejection(item.errorCode);
  const reasonText = reason ? `دلیل ردشدن: ${reason}. ` : '';
  return `کد ${code} — ${reasonText}${guidance}`;
}

export default { REJECTION_GUIDANCE, DEFAULT_REJECTION_GUIDANCE, guidanceForRejection, resubmitBannerText };
