/* Error codes shared by the local DB, the sync engine and the UI.
 * Every code maps to one Persian message; server-provided messages win when
 * they exist (see `errorMessage`). */

export const ERROR_MESSAGES = Object.freeze({
  VALIDATION_FAILED: 'اطلاعات ارسالی معتبر نیست',
  FORMULA_REQUIRED: 'هم‌بافت یا پارچه جدید است؛ درصد مصرف تار و پود را تأیید کنید',
  FORMULA_STALE:
    'فرمول این چله پس از آخرین به‌روزرسانی تغییر کرده است؛ درصدها را بازبینی و دوباره ارسال کنید',
  STOCK_INSUFFICIENT: 'موجودی کافی نیست؛ با سرپرست سالن بررسی کنید',
  STALE_REFERENCE: 'چله انتخاب‌شده روی این ماشین فعال نیست؛ ابتدا ثبت گره را کنترل کنید',
  CODE_NOT_LEASED: 'کد طاقه رزروشده برای این دستگاه معتبر نیست',
  CODE_LEASE_REVOKED: 'بازه کد طاقه این دستگاه لغو شده است',
  LEASE_OWNER_MISMATCH:
    'این طاقه با کاربر دیگری ثبت شده است؛ با همان کاربر وارد شوید و دوباره همگام‌سازی کنید',
  DUPLICATE_CODE: 'این کد طاقه قبلاً در سرور ثبت شده است',
  DUPLICATE_IN_BATCH: 'این رکورد در همین دسته ارسال تکراری است',
  UNSUPPORTED_ENTITY: 'نوع موجودیت پشتیبانی نمی‌شود',
  IDEMPOTENCY_KEY_REUSED: 'این شناسه ارسال قبلاً با اطلاعات دیگری ثبت شده است',
  LEASE_EXHAUSTED: 'کد طاقه رزروشده تمام شده است؛ برای دریافت کد جدید به اینترنت وصل شوید',
  AUTH_REQUIRED: 'نشست شما منقضی شده است؛ برای همگام‌سازی دوباره وارد شوید',
  NETWORK_ERROR: 'ارتباط با سرور برقرار نشد؛ اطلاعات در صف ارسال باقی ماند',
  SERVER_ERROR: 'ثبت اطلاعات در سرور انجام نشد؛ دوباره تلاش کنید',
  DB_NOT_READY: 'ذخیره‌سازی محلی آماده نیست؛ چند لحظه بعد دوباره تلاش کنید',
  DB_ERROR: 'ذخیره‌سازی محلی انجام نشد؛ دوباره تلاش کنید',
  DB_OWNED_ELSEWHERE: 'این برنامه در تب دیگری باز است؛ همان تب را استفاده کنید',
  ALREADY_SYNCED: 'این طاقه قبلاً در سرور ثبت شده است و قابل ارسال مجدد نیست',
  NOT_REJECTED: 'این رکورد در وضعیت ردشده نیست',
  UNKNOWN: 'خطای نامشخص رخ داد؛ دوباره تلاش کنید',
});

export function errorMessage(code, fallback) {
  if (fallback) return fallback;
  if (code && ERROR_MESSAGES[code]) return ERROR_MESSAGES[code];
  return ERROR_MESSAGES.UNKNOWN;
}

export class AppError extends Error {
  constructor(code, message, extra = {}) {
    super(message || errorMessage(code));
    this.name = 'AppError';
    this.code = code || 'UNKNOWN';
    Object.assign(this, extra);
  }
}

export function isAppError(value) {
  return Boolean(value && typeof value === 'object' && typeof value.code === 'string');
}

/* Normalises anything thrown by the DB worker / fetch layer into
 * `{code, message}` so the UI never sees raw SQL or stack traces. */
export function toAppError(err, fallbackCode = 'UNKNOWN') {
  if (err && typeof err === 'object' && typeof err.code === 'string' && typeof err.message === 'string') {
    return { code: err.code, message: err.message };
  }
  const message = err && typeof err.message === 'string' && err.message ? err.message : '';
  return { code: fallbackCode, message: message || errorMessage(fallbackCode) };
}

export default { ERROR_MESSAGES, AppError, errorMessage, isAppError, toAppError };
