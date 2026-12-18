/* «صف ارسال» - local rolls with status chips and reprint/resubmit actions. */
import { printLabel } from './labelPrint.js';
import { DEFAULT_LABEL_HEADER } from './labelPreview.js';
import { faInt, faKg, formatDateTimeFa, jalaliDisplay } from './format.js';
import { guidanceForRejection } from '../domain/rejections.js';

const STATUS_LABELS = {
  pending: 'در انتظار ارسال',
  sending: 'در حال ارسال',
  synced: 'همگام‌شده',
  rejected: 'ردشده',
};

const FILTERS = [
  { id: 'all', label: 'همه' },
  { id: 'unsent', label: 'در انتظار و در حال ارسال' },
  { id: 'synced', label: 'همگام‌شده' },
  { id: 'rejected', label: 'ردشده' },
];

function asArray(value) {
  if (Array.isArray(value)) return value;
  if (value && Array.isArray(value.items)) return value.items;
  return [];
}

function normalizeRoll(row) {
  const value = row || {};
  return {
    rollCode: Number(value.roll_code ?? value.rollCode ?? 0),
    machine: String(value.machine ?? ''),
    kalaId: Number(value.kala_id ?? 0),
    kala: String(value.kala ?? ''),
    metr: value.metr,
    weight: value.weight,
    hamPod: String(value.ham_pod ?? ''),
    hamChelle: String(value.ham_chelle ?? ''),
    shomChelle: String(value.shom_chelle ?? ''),
    chelleId: Number(value.chelle_id ?? 0),
    tarPercent: value.tar_percent,
    podPercent: value.pod_percent,
    tarikh: String(value.tarikh ?? ''),
    capturedAt: String(value.captured_at ?? ''),
    status: String(value.status ?? 'pending'),
    errorCode: String(value.error_code ?? ''),
    errorMessage: String(value.error_message ?? ''),
    serverId: value.server_id,
    syncedAt: String(value.synced_at ?? ''),
    clientUuid: String(value.client_uuid ?? ''),
  };
}

function statusChip(status) {
  const key = STATUS_LABELS[status] ? status : 'pending';
  const chip = document.createElement('span');
  chip.className = `chip chip-${key}`;
  chip.textContent = STATUS_LABELS[key];
  return chip;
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

export function createQueueView(ctx) {
  const { services, toast } = ctx;
  const { db } = services;

  const element = document.createElement('section');
  element.className = 'view queue-view';
  element.innerHTML = `
    <div class="view-head">
      <h2>صف ارسال</h2>
      <p class="view-sub">طاقه‌های ثبت‌شده روی این دستگاه؛ پس از اتصال به‌صورت خودکار ارسال می‌شوند.</p>
    </div>
    <div class="toolbar">
      <div class="filters" role="group" aria-label="فیلتر وضعیت"></div>
      <div class="toolbar-actions">
        <button type="button" class="btn btn-primary" data-role="sync">همگام‌سازی اکنون</button>
      </div>
    </div>
    <div class="queue-summary" data-role="summary"></div>
    <div class="roll-list" data-role="list"></div>`;

  const filtersBox = element.querySelector('.filters');
  const summary = element.querySelector('[data-role="summary"]');
  const listBox = element.querySelector('[data-role="list"]');
  const syncButton = element.querySelector('[data-role="sync"]');

  const state = { rolls: [], filter: 'all', labelHeader: DEFAULT_LABEL_HEADER, labelLoaded: false };

  const filterButtons = new Map();
  for (const filter of FILTERS) {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'filter-btn';
    button.dataset.filter = filter.id;
    button.textContent = filter.label;
    button.addEventListener('click', () => {
      state.filter = filter.id;
      render();
    });
    filtersBox.appendChild(button);
    filterButtons.set(filter.id, button);
  }

  function matchesFilter(roll) {
    if (state.filter === 'all') return true;
    if (state.filter === 'unsent') return roll.status === 'pending' || roll.status === 'sending';
    if (state.filter === 'synced') return roll.status === 'synced';
    if (state.filter === 'rejected') return roll.status === 'rejected';
    return true;
  }

  function renderSummary() {
    const counts = { pending: 0, sending: 0, synced: 0, rejected: 0 };
    for (const roll of state.rolls) if (counts[roll.status] != null) counts[roll.status] += 1;
    summary.textContent = `کل ${faInt(state.rolls.length)} — در صف ${faInt(counts.pending + counts.sending)} — همگام‌شده ${faInt(counts.synced)} — ردشده ${faInt(counts.rejected)}`;
    for (const filter of FILTERS) {
      const button = filterButtons.get(filter.id);
      if (!button) continue;
      let count = 0;
      if (filter.id === 'all') count = state.rolls.length;
      else if (filter.id === 'unsent') count = counts.pending + counts.sending;
      else count = counts[filter.id] || 0;
      button.textContent = `${filter.label} (${faInt(count)})`;
      button.classList.toggle('active', state.filter === filter.id);
    }
  }

  function renderCard(roll) {
    const card = document.createElement('article');
    card.className = `roll-card status-${STATUS_LABELS[roll.status] ? roll.status : 'pending'}`;
    card.dataset.code = String(roll.rollCode);

    const head = document.createElement('header');
    head.className = 'roll-card-head';
    const code = document.createElement('div');
    code.className = 'roll-code';
    code.textContent = `کد طاقه ${roll.rollCode || '—'}`;
    head.appendChild(code);
    head.appendChild(statusChip(roll.status));
    card.appendChild(head);

    const facts = document.createElement('div');
    facts.className = 'roll-facts';
    facts.appendChild(fact('تاریخ', jalaliDisplay(roll.tarikh)));
    facts.appendChild(fact('ماشین', roll.machine));
    facts.appendChild(fact('کالا', roll.kala));
    facts.appendChild(fact('متراژ', roll.metr));
    facts.appendChild(fact('وزن', roll.weight ? `${faKg(roll.weight)} کیلو` : ''));
    facts.appendChild(fact('چله', [roll.shomChelle, roll.hamChelle].filter(Boolean).join(' - ')));
    facts.appendChild(fact('هم‌بافت پود', roll.hamPod));
    if (roll.capturedAt) facts.appendChild(fact('ثبت', formatDateTimeFa(roll.capturedAt)));
    card.appendChild(facts);

    if (roll.status === 'rejected') {
      const error = document.createElement('p');
      error.className = 'roll-error';
      error.textContent = roll.errorMessage || 'سرور این طاقه را نپذیرفت.';
      card.appendChild(error);
      const guidance = document.createElement('p');
      guidance.className = 'roll-guidance';
      guidance.textContent = guidanceForRejection(roll.errorCode);
      card.appendChild(guidance);
      if (roll.errorCode) {
        const codeNote = document.createElement('small');
        codeNote.className = 'roll-error-code';
        codeNote.textContent = `کد خطا: ${roll.errorCode}`;
        card.appendChild(codeNote);
      }
    }

    const actions = document.createElement('div');
    actions.className = 'roll-actions';
    const printButton = document.createElement('button');
    printButton.type = 'button';
    printButton.className = 'btn btn-ghost';
    printButton.textContent = 'چاپ مجدد لیبل';
    printButton.dataset.action = 'print';
    printButton.dataset.code = String(roll.rollCode);
    actions.appendChild(printButton);

    if (roll.status === 'rejected') {
      const resubmitButton = document.createElement('button');
      resubmitButton.type = 'button';
      resubmitButton.className = 'btn btn-primary';
      resubmitButton.textContent = 'اصلاح و ارسال مجدد';
      resubmitButton.dataset.action = 'resubmit';
      resubmitButton.dataset.code = String(roll.rollCode);
      actions.appendChild(resubmitButton);
    }
    card.appendChild(actions);
    return card;
  }

  function render() {
    renderSummary();
    listBox.textContent = '';
    const visible = state.rolls.filter(matchesFilter);
    if (!visible.length) {
      const empty = document.createElement('div');
      empty.className = 'empty';
      empty.textContent = state.rolls.length ? 'طاقه‌ای با این فیلتر وجود ندارد.' : 'هنوز طاقه‌ای ثبت نشده است.';
      listBox.appendChild(empty);
      return;
    }
    for (const roll of visible) listBox.appendChild(renderCard(roll));
  }

  function printRoll(code) {
    const roll = state.rolls.find((item) => item.rollCode === Number(code));
    if (!roll) {
      toast('طاقه پیدا نشد؛ فهرست را دوباره بارگذاری کنید.', 'error');
      return;
    }
    printLabel(
      {
        id: roll.rollCode,
        metr: roll.metr,
        weight: roll.weight,
        hamChelle: roll.hamChelle,
        hamPod: roll.hamPod,
        shomChelle: roll.shomChelle,
      },
      state.labelHeader
    );
  }

  async function resubmitRoll(code) {
    const roll = state.rolls.find((item) => item.rollCode === Number(code));
    if (!roll) return;
    try {
      const local = await db.getLocalRollByCode(roll.rollCode);
      const record = local && local.roll ? local.roll : local;
      const status = record && record.status ? String(record.status) : roll.status;
      if (status === 'synced') {
        toast('این طاقه روی سرور ثبت شده است؛ ارسال مجدد لازم نیست.', 'info');
        return;
      }
    } catch (err) {
      /* continue with resubmit; server rejects duplicates */
    }
    if (ctx.startResubmit) {
      ctx.startResubmit({
        client_uuid: roll.clientUuid,
        roll_code: roll.rollCode,
        machine: roll.machine,
        kala_id: roll.kalaId,
        kala: roll.kala,
        metr: roll.metr,
        weight: roll.weight,
        ham_pod: roll.hamPod,
        ham_chelle: roll.hamChelle,
        shom_chelle: roll.shomChelle,
        chelle_id: roll.chelleId,
        tar_percent: roll.tarPercent,
        pod_percent: roll.podPercent,
        error_code: roll.errorCode,
        error_message: roll.errorMessage,
      });
    }
  }

  listBox.addEventListener('click', (event) => {
    const button = event.target.closest('button[data-action]');
    if (!button) return;
    const code = button.dataset.code;
    if (button.dataset.action === 'print') printRoll(code);
    else if (button.dataset.action === 'resubmit') resubmitRoll(code);
  });

  syncButton.addEventListener('click', async () => {
    if (navigator.onLine === false) {
      toast('اتصال به اینترنت برقرار نیست؛ طاقه‌ها در صف می‌مانند.', 'error');
      return;
    }
    if (ctx.requestSync) await ctx.requestSync('manual');
  });

  async function refresh() {
    try {
      const rows = asArray(await db.listRolls('all'));
      state.rolls = rows.map(normalizeRoll).sort((a, b) => {
        if (b.rollCode !== a.rollCode) return b.rollCode - a.rollCode;
        return String(b.capturedAt).localeCompare(String(a.capturedAt));
      });
      if (!state.labelLoaded) {
        try {
          const refs = (await db.listRefsForMachine('')) || {};
          const label = refs.label || {};
          if (typeof label.header === 'string' && label.header) state.labelHeader = label.header;
          state.labelLoaded = true;
        } catch (err) {
          /* keep default header */
        }
      }
      render();
    } catch (err) {
      toast((err && err.message) || 'فهرست صف ارسال خوانده نشد.', 'error');
    }
  }

  refresh();
  return { element, refresh };
}
