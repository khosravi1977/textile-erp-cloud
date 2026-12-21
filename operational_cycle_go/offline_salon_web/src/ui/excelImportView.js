/* «ورود از اکسل» tab: load an xlsx file locally, highlight the row whose
 * code (column A) equals the next roll code and place its metr / machine /
 * weight into the «ثبت طاقه» form. Never submits the form automatically. */
import { parseWorkbook, faNum, toFa } from '../domain/xlsx.js';
import { faKg, formatDateTimeFa } from './format.js';
import { planBulkRows, nextCodeFromLease, findTargetIndex, rowIsInvalid } from '../domain/excelPlan.js';

export { nextCodeFromLease, findTargetIndex, rowIsInvalid, planBulkRows } from '../domain/excelPlan.js';

export const EXCEL_STORAGE_KEY = 'offline-salon-excel-import-v1';
const MAX_FILE_BYTES = 25 * 1024 * 1024;

const ICON_UPLOAD =
  '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
  '<path d="M12 16V4m-4 4 4-4 4 4M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2"></path></svg>';

const ICON_FILE =
  '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
  '<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8l-5-5Zm0 0v5h5M8 13h8M8 17h5"></path></svg>';

const EXCEL_TEMPLATE = `
  <div class="view-head">
    <h2>ورود از اکسل</h2>
    <p class="view-sub">فایل اکسل (xlsx) با ستون‌های A: کد طاقه، B: متراژ، C: شماره ماشین و D: وزن را انتخاب کنید. ردیفی که کد آن با «کد طاقه بعدی» برابر است پیدا می‌شود تا مقادیرش را در فرم ثبت طاقه قرار دهید؛ یا با «ثبت گروهی» همه ردیف‌های پیوسته از کد طاقه بعدی یک‌جا در صف ارسال ثبت شوند.</p>
  </div>
  <div class="excel-target" data-role="target" aria-live="polite"></div>
  <div class="panel excel-bulk" data-role="bulk" hidden></div>
  <div class="panel excel-file-panel"><div data-role="file-area"></div></div>
  <div class="panel excel-table-panel" data-role="table-panel" hidden>
    <div class="excel-table-head"><strong>ردیف‌های فایل اکسل</strong><span data-role="table-meta"></span></div>
    <div class="excel-table-scroll">
      <table class="excel-table">
        <thead><tr><th>سطر</th><th>کد طاقه (A)</th><th>متراژ (B)</th><th>شماره ماشین (C)</th><th>وزن (D)</th><th>وضعیت</th><th>عملیات</th></tr></thead>
        <tbody data-role="tbody"></tbody>
      </table>
    </div>
  </div>
  <div class="error-box" data-role="error" role="alert" hidden></div>
  <input type="file" data-role="file-input" accept=".xlsx,.xlsm,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" hidden />
`;

function esc(value) {
  return String(value == null ? '' : value).replace(/[&<>"']/g, (ch) => (
    { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[ch]
  ));
}

export function createExcelImportView(ctx) {
  const db = ctx && ctx.services ? ctx.services.db : null;
  const toast = ctx && typeof ctx.toast === 'function' ? ctx.toast : () => {};

  const element = document.createElement('section');
  element.className = 'view excel-view';
  element.innerHTML = EXCEL_TEMPLATE;

  const $ = (role) => element.querySelector(`[data-role="${role}"]`);
  const els = {
    target: $('target'),
    bulk: $('bulk'),
    fileArea: $('file-area'),
    tablePanel: $('table-panel'),
    tableMeta: $('table-meta'),
    tbody: $('tbody'),
    error: $('error'),
    fileInput: $('file-input'),
  };

  const state = {
    fileName: '', sheetName: '', rows: [], savedAt: 0, lease: null,
    bulkArmed: false, bulkRunning: false, bulkResult: null,
  };

  function storage() {
    try {
      return window.localStorage;
    } catch (err) {
      return null;
    }
  }

  function loadState() {
    try {
      const store = storage();
      const raw = store ? store.getItem(EXCEL_STORAGE_KEY) : '';
      if (!raw) return;
      const saved = JSON.parse(raw);
      if (!saved || !Array.isArray(saved.rows)) return;
      state.fileName = String(saved.fileName || '');
      state.sheetName = String(saved.sheetName || '');
      state.rows = saved.rows.filter((row) => row && typeof row === 'object' && Number.isFinite(Number(row.code)));
      state.savedAt = Number(saved.savedAt) || 0;
    } catch (err) {
      /* corrupt local cache: start empty */
    }
  }

  function saveState() {
    try {
      const store = storage();
      if (!store) return;
      if (!state.rows.length) store.removeItem(EXCEL_STORAGE_KEY);
      else store.setItem(EXCEL_STORAGE_KEY, JSON.stringify({
        fileName: state.fileName,
        sheetName: state.sheetName,
        rows: state.rows,
        savedAt: state.savedAt,
      }));
    } catch (err) {
      /* storage full / disabled: keep rows in memory only */
    }
  }

  function entryResubmitting() {
    try {
      return Boolean(ctx && typeof ctx.isEntryResubmitting === 'function' && ctx.isEntryResubmitting());
    } catch (err) {
      return false;
    }
  }

  function showError(message) {
    if (!els.error) return;
    els.error.textContent = String(message || '');
    els.error.hidden = false;
  }

  function clearError() {
    if (!els.error) return;
    els.error.textContent = '';
    els.error.hidden = true;
  }

  function nextCodeInfo() {
    const lease = state.lease;
    const next = nextCodeFromLease(lease);
    if (lease && next != null) {
      const remaining = Math.max(0, Number(lease.end_code) - Number(lease.next_code) + 1);
      return { code: next, hint: `بازه رزروشده ${toFa(lease.start_code)} تا ${toFa(lease.end_code)} — باقی‌مانده ${faKg(remaining)} کد` };
    }
    if (lease) return { code: null, hint: 'بازه کد طاقه تمام شده است؛ برای دریافت کد جدید به اینترنت وصل شوید.' };
    return { code: null, hint: 'در انتظار اتصال برای دریافت کد' };
  }

  /* --------------------------------------------- target card */

  function renderTarget() {
    const box = els.target;
    if (!box) return;
    const info = nextCodeInfo();
    const next = info.code;
    const rows = state.rows || [];
    const resubmitting = entryResubmitting();
    const codeHtml = next != null ? toFa(next) : '—';
    const hintHtml = info.hint ? `<small class="excel-target-hint">${esc(info.hint)}</small>` : '';
    const head =
      '<div class="excel-target-main">' +
        '<span class="excel-target-label">کد طاقه بعدی</span>' +
        `<strong class="excel-target-code${next == null ? ' is-empty' : ''}">${codeHtml}</strong>` +
        hintHtml +
      '</div>';

    if (!rows.length) {
      box.innerHTML = head +
        '<div class="excel-target-msg">برای شروع، فایل اکسل را پایین انتخاب کنید. ردیفی که ستون A آن با <b>کد طاقه بعدی</b> برابر باشد پیدا می‌شود و مقادیر متراژ، شماره ماشین و وزن آن در فرم ثبت طاقه قرار می‌گیرد.</div>';
      return;
    }

    if (next == null) {
      box.innerHTML = head +
        '<div class="excel-target-msg">کد طاقه بعدی هنوز مشخص نیست؛ ' +
        (info.hint ? `${esc(info.hint)} ` : 'برای دریافت کد جدید باید اتصال به سرور برقرار شود. ') +
        'به‌محض مشخص‌شدن کد، ردیف متناظر در فایل به‌طور خودکار همین‌جا نمایش داده می‌شود.</div>';
      return;
    }

    const targetIdx = findTargetIndex(rows, next);
    if (targetIdx < 0) {
      const codes = rows.filter((row) => !row.duplicate).map((row) => Number(row.code)).sort((a, b) => a - b);
      let before = null;
      let after = null;
      for (const code of codes) {
        if (code < next) before = code;
        else if (code > next && after == null) {
          after = code;
          break;
        }
      }
      const near = [];
      if (before != null) near.push(`کد ${toFa(before)} (قبل)`);
      if (after != null) near.push(`کد ${toFa(after)} (بعد)`);
      const range = codes.length ? ` کدهای موجود در فایل از ${toFa(codes[0])} تا ${toFa(codes[codes.length - 1])} است.` : '';
      box.innerHTML = head +
        `<div class="excel-target-msg"><b>ردیفی با کد ${toFa(next)} در فایل اکسل پیدا نشد.</b>${range}` +
        (near.length ? ` نزدیک‌ترین کدها در فایل: ${near.join(' و ')}.` : '') + '</div>';
      return;
    }

    const row = rows[targetIdx];
    const issues = row.issues || {};
    const invalid = [];
    if (issues.metr) invalid.push('متراژ');
    if (issues.machine) invalid.push('شماره ماشین');
    if (issues.weight) invalid.push('وزن');

    function chip(label, value, key) {
      const bad = Boolean(issues[key]);
      const warn = key === 'weight' && issues.weightLarge;
      return `<div class="excel-value${bad ? ' is-bad' : ''}${warn && !bad ? ' is-warn' : ''}">` +
        `<span>${label}</span>` +
        (bad
          ? `<b>${esc(issues[key])}</b>`
          : `<b>${faNum(value)}${warn ? '<i class="excel-warn-mark" title="مقدار وزن غیرعادی بزرگ است؛ بررسی کنید">⚠</i>' : ''}</b>`) +
      '</div>';
    }

    let actionHtml;
    if (invalid.length) {
      actionHtml = `<div class="excel-target-msg"><b>ردیف کد ${toFa(row.code)} (سطر ${toFa(row.excelRow)} فایل) مقدار نامعتبر دارد (${invalid.join('، ')}) و قابل بارگذاری نیست.</b></div>`;
    } else if (resubmitting) {
      actionHtml = '<div class="excel-target-msg"><b>در حال اصلاح یک طاقه ردشده هستید؛ برای استفاده از ردیف‌های اکسل ابتدا در تب «ثبت طاقه» گزینه «انصراف از اصلاح» را بزنید.</b></div>';
    } else if (state.bulkRunning) {
      actionHtml = '<div class="excel-target-msg"><b>ثبت گروهی در حال انجام است؛ پس از پایان دوباره تلاش کنید.</b></div>';
    } else {
      actionHtml =
        '<div class="excel-target-action">' +
          '<button type="button" class="btn btn-primary" data-action="load-target">قرار دادن در فرم ثبت طاقه</button>' +
          `<small>سطر ${toFa(row.excelRow)} فایل · سپس نام کالا، چله و درصدها را بررسی و «ثبت طاقه» را بزنید</small>` +
        '</div>';
    }

    const warnHtml = issues.weightLarge
      ? `<div class="excel-target-warn">⚠ وزن این ردیف (${faNum(row.weight)} کیلوگرم) غیرعادی بزرگ است؛ پیش از ثبت در فرم بررسی کنید.</div>`
      : '';

    box.innerHTML = head +
      '<div class="excel-arrow" aria-hidden="true">←</div>' +
      '<div class="excel-values">' +
        chip('متراژ', row.metr, 'metr') +
        chip('شماره ماشین', row.machine, 'machine') +
        chip('وزن (کیلوگرم)', row.weight, 'weight') +
      '</div>' +
      actionHtml + warnHtml;
  }

  /* --------------------------------------------- bulk registration */

  function bulkStopText(stopped) {
    if (!stopped) return '';
    const code = stopped.code != null ? `کد ${toFa(stopped.code)}` : '';
    const excelRow = stopped.excelRow != null ? ` (سطر ${toFa(stopped.excelRow)} فایل)` : '';
    switch (stopped.reason) {
      case 'stock':
        return `${code}${excelRow} ثبت نشد و کد آن مصرف نشد. ${stopped.message}`;
      case 'formula':
        return `درصد مصرف ${code}${excelRow} به تأیید دستی نیاز دارد؛ همان ردیف را از تب «ثبت طاقه» با تیک تأیید درصد ثبت کنید و سپس ادامه دهید.`;
      case 'missing':
        return `ردیفی با ${code} در فایل اکسل نیست؛ ثبت گروهی همان‌جا متوقف شد.`;
      case 'invalid':
        return `ردیف ${code}${excelRow} مقدار نامعتبر دارد؛ ثبت گروهی همان‌جا متوقف شد.`;
      case 'incomplete':
        return `اطلاعات کالا/چله برای ${code}${excelRow} کامل نیست؛ همان ردیف را دستی ثبت کنید.`;
      case 'lease-exhausted':
        return 'بازه کد طاقه تمام شد؛ برای ثبت ردیف‌های بعدی به اینترنت وصل شوید تا بازه کد جدید دریافت شود.';
      case 'no-lease':
        return 'بازه کد طاقه‌ای در دسترس نیست؛ برای دریافت کد به اینترنت وصل شوید.';
      case 'lease-changed':
        return `کد طاقه بعدی تغییر کرد (${code})؛ فهرست را به‌روزرسانی و دوباره تلاش کنید.`;
      case 'resubmit':
        return 'در حال اصلاح طاقه ردشده هستید؛ ابتدا «انصراف از اصلاح» را بزنید.';
      case 'busy':
        return 'ثبت طاقه در حال انجام است؛ چند لحظه بعد دوباره تلاش کنید.';
      case 'no-rows':
        return 'ردیفی برای ثبت وجود ندارد.';
      case 'unavailable':
        return 'فرم ثبت طاقه در دسترس نیست.';
      default:
        return stopped.message || 'ثبت گروهی انجام نشد؛ دوباره تلاش کنید.';
    }
  }

  function renderBulkResult(result) {
    const count = Number(result && result.submittedCount) || 0;
    const submitted = result && Array.isArray(result.submitted) ? result.submitted : [];
    const stopped = result && result.stopped ? result.stopped : null;
    const range = submitted.length
      ? (submitted.length === 1
          ? `کد ${toFa(submitted[0].code)}`
          : `کدهای ${toFa(submitted[0].code)} تا ${toFa(submitted[submitted.length - 1].code)}`)
      : '';
    const stopNote = stopped ? bulkStopText(stopped) : '';
    const resumeNote = stopped && count > 0 && stopped.reason !== 'lease-exhausted' ? ' ادامه انجام نشد:' : '';
    const head = count > 0
      ? `${toFa(count)} طاقه ثبت گروهی شد (${range}) و در صف ارسال قرار گرفت.${resumeNote}`
      : 'هیچ طاقه‌ای ثبت نشد:';
    const tone = !stopped
      ? 'is-ok'
      : stopped.reason === 'lease-exhausted' && count > 0
        ? 'is-info'
        : count > 0 ? 'is-warn' : 'is-bad';
    return `<div class="excel-bulk-result ${tone}" role="status">${esc([head, stopNote].filter(Boolean).join(' '))}</div>`;
  }

  function renderBulk() {
    const box = els.bulk;
    if (!box) return;
    const rows = state.rows || [];
    if (!rows.length) {
      box.hidden = true;
      box.innerHTML = '';
      return;
    }
    const plan = planBulkRows(rows, state.lease);
    const hasPlan = Boolean(plan && plan.ok && plan.rows.length);
    if (!hasPlan && !state.bulkResult && !state.bulkRunning) {
      box.hidden = true;
      box.innerHTML = '';
      return;
    }
    box.hidden = false;
    const resubmitting = entryResubmitting();
    const running = Boolean(state.bulkRunning);
    const count = hasPlan ? plan.rows.length : 0;
    const range = hasPlan
      ? (count === 1 ? `کد ${toFa(plan.firstCode)}` : `کدهای ${toFa(plan.firstCode)} تا ${toFa(plan.lastCode)}`)
      : '';
    const warnCount = hasPlan ? plan.rows.filter((row) => row.issues && row.issues.weightLarge).length : 0;
    let notes = '';
    if (hasPlan && plan.blocked) {
      notes += plan.blocked.reason === 'invalid'
        ? ` ردیف کد ${toFa(plan.blocked.code)} (سطر ${toFa(plan.blocked.excelRow)} فایل) نامعتبر است و ثبت گروهی پیش از آن متوقف می‌شود.`
        : ` کد ${toFa(plan.blocked.code)} در فایل نیست و ثبت گروهی پیش از آن متوقف می‌شود.`;
    }
    if (warnCount) notes += ` ⚠ ${toFa(warnCount)} ردیف وزن غیرعادی بزرگ دارد؛ پس از ثبت در «صف ارسال» بررسی کنید.`;
    if (hasPlan && state.lease) {
      const leaseEnd = Number(state.lease.end_code);
      const beyond = rows.filter((row) => row && !row.duplicate && Number(row.code) > leaseEnd).length;
      if (beyond > 0) notes += ` ${toFa(beyond)} ردیف با کد بزرگ‌تر از ${toFa(leaseEnd)} در فایل هست که پس از دریافت بازه کد جدید (با اتصال به اینترنت) قابل ثبت است.`;
    }
    const armed = Boolean(state.bulkArmed) && hasPlan && !running && !resubmitting;

    let html =
      '<div class="excel-bulk-head">' +
        '<strong>ثبت گروهی از روی فایل اکسل</strong>' +
        (hasPlan
          ? `<div class="excel-bulk-summary">${toFa(count)} طاقه (${range}) به ترتیب از کد طاقه بعدی، با همان قواعد ثبت دستی (کالا، چله و درصدهای خودکار) ساخته و در صف ارسال ثبت می‌شود.${esc(notes)}</div>`
          : '') +
      '</div>';

    if (running) {
      html += '<div class="excel-bulk-state" role="status">در حال ثبت گروهی؛ صفحه را نبندید…</div>';
    } else if (!hasPlan) {
      /* Only the finished result is shown; no further rows can be placed now. */
    } else if (resubmitting) {
      html += '<div class="excel-bulk-state">در حال اصلاح یک طاقه ردشده هستید؛ برای ثبت گروهی ابتدا «انصراف از اصلاح» را بزنید.</div>';
    } else if (armed) {
      html +=
        '<div class="excel-bulk-confirm" role="alertdialog" aria-label="تأیید ثبت گروهی">' +
          `<p><b>${toFa(count)} طاقه (${range})</b> در صف ارسال ثبت می‌شوند. پیش‌نویس فعلی فرم ثبت طاقه پاک می‌شود، ارسال به سرور خودکار پس از برقراری اتصال انجام می‌شود و لیبل‌ها از «صف ارسال» چاپ می‌شوند. مطمئن هستید؟</p>` +
          '<div class="excel-bulk-actions">' +
            `<button type="button" class="btn btn-primary" data-action="bulk-confirm">تأیید و ثبت ${toFa(count)} طاقه</button>` +
            '<button type="button" class="btn" data-action="bulk-cancel">انصراف</button>' +
          '</div>' +
        '</div>';
    } else {
      html +=
        '<div class="excel-bulk-actions">' +
          `<button type="button" class="btn" data-action="bulk-arm">ثبت گروهی ${toFa(count)} طاقه</button>` +
        '</div>';
    }
    if (state.bulkResult) html += renderBulkResult(state.bulkResult);
    box.innerHTML = html;
  }

  async function runBulk() {
    if (state.bulkRunning) return;
    const rows = state.rows.slice();
    state.bulkRunning = true;
    state.bulkArmed = false;
    state.bulkResult = null;
    render();
    let result;
    try {
      result = ctx && typeof ctx.bulkSubmitExcelRows === 'function'
        ? await ctx.bulkSubmitExcelRows(rows)
        : { ok: false, submitted: [], submittedCount: 0, requested: rows.length, stopped: { reason: 'unavailable' } };
    } catch (err) {
      result = {
        ok: false, submitted: [], submittedCount: 0, requested: rows.length,
        stopped: { reason: 'error', message: (err && err.message) || '' },
      };
    }
    state.bulkRunning = false;
    state.bulkArmed = false;
    state.bulkResult = result || null;
    await refresh();
    const count = Number(result && result.submittedCount) || 0;
    if (count > 0) {
      toast(
        result.stopped
          ? `${toFa(count)} طاقه ثبت گروهی شد؛ ثبت در ادامه متوقف شد.`
          : `${toFa(count)} طاقه ثبت گروهی شد و در صف ارسال قرار گرفت.`,
        result.stopped ? 'info' : 'success',
        7000
      );
    } else if (result && result.stopped) {
      toast(bulkStopText(result.stopped), 'error', 7000);
    }
  }

  /* --------------------------------------------- file picker */

  function renderFile() {
    const area = els.fileArea;
    if (!area) return;
    if (!state.rows.length) {
      area.innerHTML =
        '<div class="excel-drop" data-action="pick-file" role="button" tabindex="0" aria-label="انتخاب فایل اکسل">' +
          ICON_UPLOAD +
          '<strong>فایل اکسل را اینجا رها کنید</strong>' +
          '<span>یا برای انتخاب فایل از روی رایانه کلیک کنید — پسوند xlsx</span>' +
          '<span class="excel-drop-format">ستون A: کد طاقه · ستون B: متراژ · ستون C: شماره ماشین · ستون D: وزن</span>' +
        '</div>';
      return;
    }
    const when = state.savedAt ? formatDateTimeFa(state.savedAt) : '';
    area.innerHTML =
      '<div class="excel-filebar">' +
        `<span class="excel-file-icon">${ICON_FILE}</span>` +
        '<div class="excel-file-meta">' +
          `<strong>${esc(state.fileName || 'فایل اکسل')}</strong>` +
          `<small>${toFa(state.rows.length)} ردیف` +
            (state.sheetName ? ` · شیت «${esc(state.sheetName)}»` : '') +
            (when ? ` · ${esc(when)}` : '') +
          '</small>' +
        '</div>' +
        '<button type="button" class="btn" data-action="pick-file"' + (state.bulkRunning ? ' disabled' : '') + '>تغییر فایل</button>' +
        '<button type="button" class="btn" data-action="clear-file"' + (state.bulkRunning ? ' disabled' : '') + '>حذف فایل</button>' +
      '</div>';
  }

  /* --------------------------------------------- rows table */

  function renderTable() {
    const rows = state.rows || [];
    if (!rows.length) {
      if (els.tablePanel) els.tablePanel.hidden = true;
      if (els.tbody) els.tbody.innerHTML = '';
      if (els.tableMeta) els.tableMeta.textContent = '';
      return;
    }
    if (els.tablePanel) els.tablePanel.hidden = false;
    const next = nextCodeFromLease(state.lease);
    const targetIdx = findTargetIndex(rows, next);
    const resubmitting = entryResubmitting();
    if (els.tableMeta) {
      els.tableMeta.textContent = `${toFa(rows.length)} ردیف` +
        (targetIdx >= 0 ? ` · ردیف کد ${toFa(next)} (سطر ${toFa(rows[targetIdx].excelRow)}) با کد طاقه بعدی مطابقت دارد` : '');
    }

    const html = [];
    for (let index = 0; index < rows.length; index += 1) {
      const row = rows[index];
      const issues = row.issues || {};
      const bad = rowIsInvalid(row);
      const isTarget = index === targetIdx;
      const past = !row.duplicate && next != null && Number(row.code) < next;
      const cls = [];
      if (isTarget) cls.push('is-target');
      if (past) cls.push('is-past');
      if (row.duplicate) cls.push('is-dup');

      let chipHtml;
      if (row.duplicate) chipHtml = '<span class="excel-chip warn">تکراری</span>';
      else if (isTarget) chipHtml = '<span class="excel-chip next">کد بعدی</span>';
      else if (bad) chipHtml = '<span class="excel-chip bad">ناقص</span>';
      else if (past) chipHtml = '<span class="excel-chip past">گذشته</span>';
      else if (next != null) chipHtml = '<span class="excel-chip future">بعدی</span>';
      else chipHtml = '<span class="excel-chip past">—</span>';

      const weightWarn = issues.weightLarge
        ? '<i class="excel-warn-mark" title="مقدار وزن غیرعادی بزرگ است؛ بررسی کنید">⚠</i>'
        : '';
      const cell = (value, key) => (issues[key] ? `<span class="excel-bad-val">${esc(issues[key])}</span>` : faNum(value));
      const disabled = bad || row.duplicate || resubmitting || state.bulkRunning;
      const title = row.duplicate
        ? 'کد تکراری است'
        : bad
          ? 'مقدار نامعتبر دارد'
          : resubmitting
            ? 'در حال اصلاح طاقه ردشده هستید'
            : 'قرار دادن این ردیف در فرم ثبت طاقه';
      const button = `<button type="button" class="btn excel-row-btn" data-action="load-row" data-idx="${index}"${disabled ? ' disabled' : ''} title="${title}">قرار دادن</button>`;

      html.push(
        `<tr${cls.length ? ` class="${cls.join(' ')}"` : ''}>` +
          `<td>${toFa(row.excelRow)}</td>` +
          `<td><b>${toFa(row.code)}</b></td>` +
          `<td class="num">${cell(row.metr, 'metr')}</td>` +
          `<td class="num">${cell(row.machine, 'machine')}</td>` +
          `<td class="num">${cell(row.weight, 'weight')}${weightWarn}</td>` +
          `<td>${chipHtml}</td>` +
          `<td>${button}</td>` +
        '</tr>'
      );
    }
    if (els.tbody) els.tbody.innerHTML = html.join('');
  }

  function render() {
    renderTarget();
    renderBulk();
    renderFile();
    renderTable();
  }

  /* --------------------------------------------- actions */

  function loadRowInForm(row) {
    if (!row) return;
    if (state.bulkRunning) {
      toast('ثبت گروهی در حال انجام است؛ چند لحظه بعد دوباره تلاش کنید.', 'error');
      return;
    }
    if (rowIsInvalid(row)) {
      toast('این ردیف مقدار نامعتبر دارد و در فرم قرار نگرفت.', 'error');
      return;
    }
    const apply = ctx && typeof ctx.applyExcelRow === 'function' ? ctx.applyExcelRow : null;
    if (!apply) {
      toast('فرم ثبت طاقه در دسترس نیست.', 'error');
      return;
    }
    let result;
    try {
      result = apply(row);
    } catch (err) {
      result = { ok: false, reason: 'error' };
    }
    if (!result || !result.ok) {
      const reason = result && result.reason;
      if (reason === 'resubmit') {
        toast('در حال اصلاح طاقه ردشده هستید؛ برای استفاده از ردیف اکسل ابتدا «انصراف از اصلاح» را بزنید.', 'error', 7000);
      } else if (reason === 'busy') {
        toast('ثبت طاقه در حال انجام است؛ چند لحظه بعد دوباره تلاش کنید.', 'error');
      } else if (reason === 'machine') {
        toast('شماره ماشین این ردیف نامعتبر است.', 'error');
      } else if (reason === 'invalid') {
        toast('این ردیف مقدار نامعتبر دارد و در فرم قرار نگرفت.', 'error');
      } else {
        toast('قرار دادن ردیف در فرم ثبت طاقه انجام نشد.', 'error');
      }
      return;
    }
    const weightNote = row.issues && row.issues.weightLarge ? ' توجه: وزن این ردیف غیرعادی بزرگ است؛ بررسی کنید.' : '';
    const machineNote = result.knownMachine === false
      ? ` توجه: شماره ماشین ${toFa(row.machine)} در اطلاعات مرجع این دستگاه پیدا نشد؛ کالا و چله را دستی انتخاب کنید.`
      : '';
    toast(
      `ردیف کد ${toFa(row.code)} در فرم ثبت طاقه قرار گرفت؛ نام کالا، چله و درصدها را بررسی و «ثبت طاقه» را بزنید.` + weightNote + machineNote,
      result.knownMachine === false ? 'info' : 'success',
      6500
    );
  }

  function clearFile() {
    state.fileName = '';
    state.sheetName = '';
    state.rows = [];
    state.savedAt = 0;
    state.bulkArmed = false;
    state.bulkResult = null;
    saveState();
    clearError();
    render();
  }

  function readWithFileReader(file) {
    return new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve(reader.result);
      reader.onerror = () => reject(reader.error || new Error('read failed'));
      reader.readAsArrayBuffer(file);
    });
  }

  function handleFile(file) {
    if (!file || state.bulkRunning) return;
    clearError();
    const name = String(file.name || 'file.xlsx');
    if (!/\.(xlsx|xlsm)$/i.test(name)) {
      showError('فقط فایل اکسل با پسوند xlsx پشتیبانی می‌شود.');
      return;
    }
    if (Number(file.size) > MAX_FILE_BYTES) {
      showError('حجم فایل اکسل بیش از ۲۵ مگابایت است.');
      return;
    }
    let promise;
    try {
      promise = typeof file.arrayBuffer === 'function' ? file.arrayBuffer() : readWithFileReader(file);
    } catch (err) {
      showError('خواندن فایل ممکن نشد.');
      return;
    }
    Promise.resolve(promise).then((buffer) => {
      let workbook;
      try {
        workbook = parseWorkbook(new Uint8Array(buffer));
      } catch (err) {
        showError('خواندن فایل ممکن نشد: ' + (err && err.message ? err.message : 'خطای نامشخص'));
        return;
      }
      if (!workbook.rows.length) {
        showError('در این فایل ردیف معتبری پیدا نشد. ستون A باید کد طاقه (عدد) و ستون‌های B، C و D به‌ترتیب متراژ، شماره ماشین و وزن باشند.');
        return;
      }
      state.fileName = name;
      state.sheetName = workbook.sheetName || '';
      state.rows = workbook.rows;
      state.savedAt = Date.now();
      state.bulkArmed = false;
      state.bulkResult = null;
      saveState();
      render();
      toast(`فایل «${name}» خوانده شد — ${toFa(workbook.rows.length)} ردیف`, 'success');
    }, () => {
      showError('خواندن فایل ممکن نشد.');
    });
  }

  function hasFileDrag(event) {
    const dt = event && event.dataTransfer;
    if (!dt || !dt.types) return false;
    for (const type of Array.from(dt.types)) if (type === 'Files') return true;
    return false;
  }

  function pickFile() {
    if (!els.fileInput) return;
    els.fileInput.value = '';
    els.fileInput.click();
  }

  /* --------------------------------------------- DOM events */

  element.addEventListener('click', (event) => {
    const actionEl = event.target && typeof event.target.closest === 'function' ? event.target.closest('[data-action]') : null;
    if (!actionEl || !element.contains(actionEl)) return;
    const action = actionEl.getAttribute('data-action');
    if (action === 'bulk-arm') {
      if (state.bulkRunning || entryResubmitting()) return;
      state.bulkArmed = true;
      renderBulk();
      const confirmButton = els.bulk && els.bulk.querySelector('[data-action="bulk-confirm"]');
      if (confirmButton && typeof confirmButton.focus === 'function') confirmButton.focus();
    } else if (action === 'bulk-cancel') {
      state.bulkArmed = false;
      renderBulk();
    } else if (action === 'bulk-confirm') {
      if (!state.bulkArmed || state.bulkRunning || entryResubmitting()) return;
      runBulk();
    } else if (action === 'pick-file') {
      if (state.bulkRunning) return;
      pickFile();
    } else if (action === 'clear-file') {
      if (state.bulkRunning) return;
      clearFile();
    } else if (action === 'load-target') {
      const next = nextCodeFromLease(state.lease);
      const index = findTargetIndex(state.rows, next);
      if (index >= 0) loadRowInForm(state.rows[index]);
    } else if (action === 'load-row') {
      const index = Number(actionEl.getAttribute('data-idx'));
      if (Number.isFinite(index) && index >= 0 && index < state.rows.length) loadRowInForm(state.rows[index]);
    }
  });

  element.addEventListener('keydown', (event) => {
    if (event.key !== 'Enter' && event.key !== ' ') return;
    const target = event.target;
    if (target && target.classList && target.classList.contains('excel-drop')) {
      event.preventDefault();
      target.click();
    }
  });

  if (els.fileInput) {
    els.fileInput.addEventListener('change', () => {
      const file = els.fileInput.files && els.fileInput.files[0];
      els.fileInput.value = '';
      if (file) handleFile(file);
    });
  }

  element.addEventListener('dragover', (event) => {
    if (!hasFileDrag(event)) return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = 'copy';
    const dropZone = element.querySelector('.excel-drop');
    if (dropZone) dropZone.classList.add('drag');
  });
  element.addEventListener('dragleave', (event) => {
    if (event.relatedTarget && element.contains(event.relatedTarget)) return;
    const dropZone = element.querySelector('.excel-drop');
    if (dropZone) dropZone.classList.remove('drag');
  });
  element.addEventListener('drop', (event) => {
    if (!hasFileDrag(event)) return;
    event.preventDefault();
    const dropZone = element.querySelector('.excel-drop');
    if (dropZone) dropZone.classList.remove('drag');
    const files = event.dataTransfer && event.dataTransfer.files;
    if (files && files.length) handleFile(files[0]);
  });

  async function refresh() {
    let lease = null;
    try {
      lease = db && typeof db.getActiveLease === 'function' ? await db.getActiveLease('production_roll') : null;
    } catch (err) {
      lease = state.lease || null;
    }
    state.lease = lease || null;
    state.bulkArmed = false;
    render();
  }

  loadState();
  render();
  refresh();

  return { element, refresh };
}
