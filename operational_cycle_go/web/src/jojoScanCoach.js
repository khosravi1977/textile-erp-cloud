// Pure, read-only labels for the JoJo loading/scan coach. No network or writes.
export const JOJO_SCAN_COACH_RULES = Object.freeze([
  'اسکن فقط بررسی اولیه است، نه تأیید؛ تا پاسخ موفق سرور به درخواست تأیید نرسد، طاقه تأییدشده نیست.',
  'طاقهٔ ردشده یا دارای مغایرت، تأییدشده نیست و باید اصلاح شود.',
  'این همراه فقط‌خواندنی است؛ هیچ تأیید، ثبت یا ارسالی را خودکار انجام نمی‌دهد و درخواست تازه‌ای به سرور نمی‌فرستد.',
  'خروج یا ترک این صفحه به معنی پایان یا تکمیل بارگیری نیست.',
  'در خطا یا نبود پاسخ، وضعیت نامشخص است؛ شمارشی حدس زده نمی‌شود.',
]);

function persianCount(value) {
  return Number(value).toLocaleString('fa-IR');
}

// Confirmed rows are the only counts GET /loading/<token> actually carries.
// totals.count and items.length come from the same response and must agree.
function confirmedCount(state) {
  const totals = state && state.totals;
  const total = totals && typeof totals.count === 'number' && Number.isInteger(totals.count) && totals.count >= 0
    ? totals.count
    : null;
  const rows = state && Array.isArray(state.items) ? state.items.length : null;
  if (total !== null && rows !== null && total !== rows) return null;
  return total !== null ? total : rows;
}

export function jojoScanCoachModel({ token, state, loadFailed = false, candidate = null } = {}) {
  const tokenPresent = typeof token === 'string' && token.trim().length > 0;
  const session = state && typeof state === 'object' && state.session && typeof state.session === 'object' ? state.session : null;
  const sessionStatus = session && typeof session.status === 'string' ? session.status.trim() : '';
  const statusActive = sessionStatus.toLowerCase() === 'active';
  const rejectedState = Boolean(state && state.success === false);
  const active = Boolean(tokenPresent && !loadFailed && session && !rejectedState && statusActive);

  let badge;
  let statusLabel;
  if (active) {
    badge = 'فعال — طبق پاسخ سرور';
    statusLabel = `وضعیت جلسه در پاسخ سرور: ${sessionStatus} (فعال).`;
  } else if (!tokenPresent) {
    badge = 'نامشخص — فعال تأیید نشده';
    statusLabel = 'توکن جلسهٔ بارگیری در نشانی صفحه نیست؛ جلسه‌ای برای این همراه شناسایی نشد و وضعیت نامشخص است.';
  } else if (loadFailed) {
    badge = 'نامشخص — فعال تأیید نشده';
    statusLabel = 'خواندن وضعیت جلسه از سرور ناموفق بود؛ ممکن است آخرین دادهٔ نمایش‌داده‌شده کهنه باشد و فعال بودن جلسه تأیید نشده است.';
  } else if (session && sessionStatus && !statusActive) {
    badge = 'نامشخص — فعال تأیید نشده';
    statusLabel = `وضعیت جلسه در پاسخ سرور: ${sessionStatus} — فعال نیست.`;
  } else if (state) {
    badge = 'نامشخص — فعال تأیید نشده';
    statusLabel = 'پاسخ سرور وضعیت جلسهٔ فعال را تأیید نمی‌کند؛ وضعیت نامشخص است.';
  } else {
    badge = 'نامشخص — فعال تأیید نشده';
    statusLabel = 'وضعیت جلسه هنوز از سرور خوانده نشده است؛ وضعیت نامشخص است.';
  }

  const confirmed = active ? confirmedCount(state) : null;
  const hasCandidate = Boolean(candidate && candidate.id);
  const mismatchedCandidate = hasCandidate && candidate.matches === false;
  const pending = active ? (hasCandidate && !mismatchedCandidate ? 1 : 0) : null;

  let pendingNote = '';
  if (active) {
    if (mismatchedCandidate) pendingNote = 'یک مورد مغایر روی این دستگاه؛ نیازمند اصلاح و بررسی دوباره است و تأیید مجاز نیست.';
    else if (hasCandidate && !mismatchedCandidate) pendingNote = 'اسکن‌شده و هنوز تأیید نشده؛ تأیید سرور لازم است.';
    else pendingNote = 'موردی در انتظار تأیید نیست.';
  }

  return {
    active,
    badge,
    statusLabel,
    confirmedLabel: confirmed === null ? 'نامشخص' : persianCount(confirmed),
    pendingLabel: pending === null ? 'نامشخص' : persianCount(pending),
    pendingNote,
    missingCountsLabel: 'اسکن‌شده و باقیمانده: نامشخص — پاسخ سرور شمارش اسکن‌شده یا باقیمانده را نمی‌فرستد.',
    rules: JOJO_SCAN_COACH_RULES,
  };
}
