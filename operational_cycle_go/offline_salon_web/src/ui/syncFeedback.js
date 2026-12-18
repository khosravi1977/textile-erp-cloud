/* Turns the sync engine outcome into one clear Persian operator message. */
import { faInt } from './format.js';

export function syncFeedback(result) {
  const outcome = result || {};
  if (outcome.skipped === 'offline' || outcome.status === 'offline') {
    return { kind: 'error', message: 'اتصال به اینترنت برقرار نیست؛ طاقه‌ها در صف می‌مانند.' };
  }
  if (outcome.skipped === 'busy' || outcome.skipped === 'locked') {
    return { kind: 'info', message: 'همگام‌سازی در حال اجراست؛ نتیجه پس از پایان نمایش داده می‌شود.' };
  }
  if (outcome.skipped === 'no-locks' || outcome.skipped === 'lock-error') {
    return {
      kind: 'error',
      message: outcome.message || 'همگام‌سازی چندتبی در این مرورگر ممکن نشد؛ فقط یک تب از برنامه باز باشد.',
    };
  }
  if (outcome.status === 'auth') {
    return { kind: 'error', message: outcome.message || 'نشست شما منقضی شده است؛ دوباره وارد شوید.' };
  }
  if (outcome.status === 'error') {
    return { kind: 'error', message: outcome.message || 'همگام‌سازی انجام نشد؛ دوباره تلاش کنید.' };
  }
  if (outcome.status === 'done') {
    const synced = Number(outcome.synced || 0);
    const rejected = Number(outcome.rejected || 0);
    const pending = Number(outcome.pending || 0);
    if (!synced && !rejected && !pending) {
      return { kind: 'info', message: 'صف خالی است؛ همه طاقه‌ها همگام‌اند.' };
    }
    const parts = [];
    if (synced) parts.push(`${faInt(synced)} طاقه ثبت شد`);
    if (rejected) parts.push(`${faInt(rejected)} طاقه رد شد و در «بازبینی ردشده‌ها» نیاز به اصلاح دارد`);
    if (pending) parts.push(`${faInt(pending)} طاقه در صف ماند و دوباره تلاش می‌شود`);
    return {
      kind: rejected || pending ? 'error' : 'success',
      message: `همگام‌سازی انجام شد: ${parts.join('؛ ')}.`,
    };
  }
  if (outcome.skipped === 'idle') {
    return { kind: 'info', message: 'صف خالی است و اطلاعات مرجع به‌روز است.' };
  }
  if (outcome.ok === true) {
    return { kind: 'success', message: 'همگام‌سازی انجام شد.' };
  }
  return { kind: 'info', message: 'درخواست همگام‌سازی ثبت شد.' };
}

export default syncFeedback;
