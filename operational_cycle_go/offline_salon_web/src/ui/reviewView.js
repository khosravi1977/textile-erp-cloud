/* «بازبینی ردشده‌ها» - authoritative server rejections with resubmit / archive. */
import { faKg, formatDateTimeFa, jalaliDisplay } from './format.js';

const GUIDANCE = {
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
};

function asArray(value) {
  if (Array.isArray(value)) return value;
  if (value && Array.isArray(value.items)) return value.items;
  return [];
}

function parsePayload(item) {
  if (item && item.payload && typeof item.payload === 'object') return item.payload;
  if (item && typeof item.payload_json === 'string') {
    try {
      const parsed = JSON.parse(item.payload_json);
      return parsed && typeof parsed === 'object' ? parsed : {};
    } catch (err) {
      return {};
    }
  }
  return {};
}

function normalizeRejected(item) {
  const row = item || {};
  const payload = parsePayload(row);
  const roll = row.roll && typeof row.roll === 'object' ? row.roll : {};
  const pick = (key, fallback) => {
    if (payload[key] != null) return payload[key];
    if (roll[key] != null) return roll[key];
    if (row[key] != null) return row[key];
    return fallback;
  };
  return {
    clientUuid: String(row.client_uuid ?? row.clientUuid ?? ''),
    rollCode: Number(pick('roll_code', 0)),
    machine: String(pick('machine', '')),
    kalaId: Number(pick('kala_id', 0)),
    kala: String(pick('kala', '')),
    metr: pick('metr', ''),
    weight: pick('weight', ''),
    hamPod: String(pick('ham_pod', '')),
    hamChelle: String(pick('ham_chelle', '')),
    shomChelle: String(pick('shom_chelle', '')),
    chelleId: Number(pick('chelle_id', 0)),
    tarPercent: pick('tar_percent', 50),
    podPercent: pick('pod_percent', 50),
    tarikh: String(pick('tarikh', '')),
    capturedAt: String(row.captured_at ?? roll.captured_at ?? ''),
    errorCode: String(row.error_code ?? ''),
    errorMessage: String(row.error_message ?? ''),
  };
}

function guidanceFor(errorCode) {
  return GUIDANCE[errorCode] || 'اطلاعات را اصلاح کنید و دوباره ارسال کنید؛ در صورت تکرار با سرپرست تماس بگیرید.';
}

function fact(label, value) {
  const span = document.createElement('span');
  const key = document.createElement('em');
  key.textContent = label + ': ';
  const val = document.createElement('b');
  val.textContent = value == null || value === '' ? '—' : String(value);
  span.appendChild(key);
  span.appendChild(val);
  return span;
}

export function createReviewView(ctx) {
  const { services, toast } = ctx;
  const { db } = services;

  const element = document.createElement('section');
  element.className = 'view review-view';
  element.innerHTML = `
    <div class="view-head">
      <h2>بازبینی ردشده‌ها</h2>
      <p class="view-sub">طاقه‌هایی که سرور آن‌ها را نپذیرفته است. کد طاقه رزروشده باقی می‌ماند؛ فیلدها را اصلاح و دوباره ارسال کنید.</p>
    </div>
    <div class="review-list" data-role="list"></div>`;

  const listBox = element.querySelector('[data-role="list"]');
  const state = { items: [] };

  function renderEmpty() {
    const empty = document.createElement('div');
    empty.className = 'empty';
    empty.textContent = 'طاقه ردشده‌ای برای بازبینی نیست.';
    listBox.appendChild(empty);
  }

  function renderCard(item) {
    const card = document.createElement('article');
    card.className = 'review-card';
    card.dataset.uuid = item.clientUuid;

    const head = document.createElement('header');
    head.className = 'review-head';
    const code = document.createElement('b');
    code.textContent = `کد طاقه ${item.rollCode || '—'}`;
    head.appendChild(code);
    const chip = document.createElement('span');
    chip.className = 'chip chip-rejected';
    chip.textContent = 'ردشده';
    head.appendChild(chip);
    card.appendChild(head);

    const message = document.createElement('p');
    message.className = 'review-error';
    message.textContent = item.errorMessage || 'سرور این طاقه را نپذیرفت.';
    card.appendChild(message);

    if (item.errorCode) {
      const codeNote = document.createElement('small');
      codeNote.className = 'review-code';
      codeNote.textContent = `کد خطا: ${item.errorCode}`;
      card.appendChild(codeNote);
    }

    const facts = document.createElement('div');
    facts.className = 'review-facts';
    facts.appendChild(fact('تاریخ', jalaliDisplay(item.tarikh)));
    facts.appendChild(fact('ماشین', item.machine));
    facts.appendChild(fact('کالا', item.kala));
    facts.appendChild(fact('متراژ', item.metr));
    facts.appendChild(fact('وزن', item.weight ? `${faKg(item.weight)} کیلو` : ''));
    facts.appendChild(fact('چله', [item.shomChelle, item.hamChelle].filter(Boolean).join(' - ')));
    facts.appendChild(fact('هم‌بافت پود', item.hamPod));
    if (item.capturedAt) facts.appendChild(fact('زمان ثبت', formatDateTimeFa(item.capturedAt)));
    card.appendChild(facts);

    const guidance = document.createElement('p');
    guidance.className = 'review-guidance';
    guidance.textContent = guidanceFor(item.errorCode);
    card.appendChild(guidance);

    const actions = document.createElement('div');
    actions.className = 'review-actions';

    const resubmit = document.createElement('button');
    resubmit.type = 'button';
    resubmit.className = 'btn btn-primary';
    resubmit.textContent = 'اصلاح و ارسال مجدد';
    resubmit.dataset.action = 'resubmit';
    resubmit.dataset.uuid = item.clientUuid;
    actions.appendChild(resubmit);

    const archive = document.createElement('button');
    archive.type = 'button';
    archive.className = 'btn btn-ghost';
    archive.textContent = 'بایگانی';
    archive.dataset.action = 'archive';
    archive.dataset.uuid = item.clientUuid;
    actions.appendChild(archive);

    card.appendChild(actions);
    return card;
  }

  function render() {
    listBox.textContent = '';
    if (!state.items.length) {
      renderEmpty();
      return;
    }
    for (const item of state.items) listBox.appendChild(renderCard(item));
  }

  function toResubmitItem(item) {
    return {
      client_uuid: item.clientUuid,
      roll_code: item.rollCode,
      machine: item.machine,
      kala_id: item.kalaId,
      kala: item.kala,
      metr: item.metr,
      weight: item.weight,
      ham_pod: item.hamPod,
      ham_chelle: item.hamChelle,
      shom_chelle: item.shomChelle,
      chelle_id: item.chelleId,
      tar_percent: item.tarPercent,
      pod_percent: item.podPercent,
    };
  }

  async function handleResubmit(uuid) {
    const item = state.items.find((entry) => entry.clientUuid === uuid);
    if (!item) return;
    try {
      const local = await db.getLocalRollByCode(item.rollCode);
      const record = local && local.roll ? local.roll : local;
      if (record && String(record.status) === 'synced') {
        toast('این طاقه روی سرور ثبت شده است؛ ارسال مجدد لازم نیست.', 'info');
        return;
      }
    } catch (err) {
      /* let the server reject duplicates */
    }
    if (ctx.startResubmit) ctx.startResubmit(toResubmitItem(item));
  }

  async function handleArchive(uuid) {
    if (!window.confirm('این طاقه ردشده از فهرست بازبینی بایگانی شود؟ (سابقه آن حفظ می‌شود)')) return;
    try {
      await db.archiveRejected(uuid);
      toast('طاقه ردشده بایگانی شد.', 'success');
      await refresh();
      if (ctx.refreshShell) ctx.refreshShell();
    } catch (err) {
      toast((err && err.message) || 'بایگانی طاقه انجام نشد.', 'error');
    }
  }

  listBox.addEventListener('click', (event) => {
    const button = event.target.closest('button[data-action]');
    if (!button) return;
    const uuid = button.dataset.uuid;
    if (button.dataset.action === 'resubmit') handleResubmit(uuid);
    else if (button.dataset.action === 'archive') handleArchive(uuid);
  });

  async function refresh() {
    try {
      const rows = asArray(await db.listRejected());
      state.items = rows
        .map(normalizeRejected)
        .filter((item) => item.clientUuid)
        .sort((a, b) => b.rollCode - a.rollCode);
      render();
    } catch (err) {
      toast((err && err.message) || 'فهرست ردشده‌ها خوانده نشد.', 'error');
    }
  }

  refresh();
  return { element, refresh };
}
