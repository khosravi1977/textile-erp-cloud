import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { parseWorkbook, toFa } from '../src/domain/xlsx.js';
import { planBulkRows } from '../src/domain/excelPlan.js';
import { createEntryForm } from '../src/ui/entryForm.js';
import { createExcelImportView, EXCEL_STORAGE_KEY } from '../src/ui/excelImportView.js';
import { DRAFT_KEY } from '../src/ui/entryDraft.js';

const { previewUpdate } = vi.hoisted(() => ({ previewUpdate: vi.fn() }));

vi.mock('../src/ui/labelPreview.js', () => ({
  DEFAULT_LABEL_HEADER: 'بافندگی پرگل',
  createLabelPreview: () => ({ element: {}, update: previewUpdate }),
}));
vi.mock('../src/ui/labelPrint.js', () => ({ printLabel: vi.fn() }));

const fixture = (name) => new Uint8Array(readFileSync(resolve(import.meta.dirname, 'fixtures/excel', name)));
const book = parseWorkbook(fixture('Book1.xlsx'));
const byCode = new Map(book.rows.map((row) => [row.code, row]));
const rowOf = (code, machine, metr, weight, excelRow = code - 364) => ({ code, machine, metr, weight, issues: {}, excelRow });

class TestNode {
  constructor(tag = 'div') {
    this.tag = tag;
    this.value = '';
    this.checked = false;
    this.children = [];
    this.listeners = new Map();
    this.roles = new Map();
    this.elements = {};
    this.attrs = {};
    this.focused = false;
    this.hidden = false;
    this.text = '';
    this.markup = '';
    this.classList = { toggle: vi.fn(), contains: () => false };
  }

  setAttribute(name, value) {
    this.attrs[name] = String(value);
  }

  removeAttribute(name) {
    delete this.attrs[name];
  }

  focus() {
    this.focused = true;
  }

  set textContent(value) {
    this.text = value;
    this.children = [];
    if (this.tag === 'select') this.value = '';
  }

  get textContent() {
    return this.text || '';
  }

  set innerHTML(markup) {
    this.markup = String(markup);
    for (const match of this.markup.matchAll(/<(\w+)\b([^>]*)>/g)) {
      const node = new TestNode(match[1]);
      const role = /data-role="([^"]+)"/.exec(match[2]);
      const name = /\bname="([^"]+)"/.exec(match[2]);
      if (role) this.roles.set(role[1], node);
      if (name) this.elements[name[1]] = node;
    }
    const form = this.roles.get('form');
    if (form) form.elements = this.elements;
  }

  get innerHTML() {
    return this.markup;
  }

  querySelector(selector) {
    const role = /data-role="([^"]+)"/.exec(selector);
    if (role) return this.roles.get(role[1]) || new TestNode();
    return new TestNode();
  }

  appendChild(node) {
    this.children.push(node);
    return node;
  }

  addEventListener(name, listener) {
    this.listeners.set(name, listener);
  }

  contains() {
    return true;
  }
}

const referencesFor = ({ configured = true } = {}) => ({
  machines: [
    {
      machine: '14',
      active_chelle: { chelle_id: 11, shom_chelle: '2011', hambaft: 'تار نمونه', machine: '14' },
      recent_chelles: [{ chelle_id: 11, shom_chelle: '2011', hambaft: 'تار نمونه', machine: '14' }],
      last_roll: {
        roll_code: 396, kala_id: 2, kala: 'پارچه تایر', chelle_id: 11, shom_chelle: '2011',
        ham_chelle: 'تار نمونه', ham_pod: 'پود نمونه', tar_percent: 40, pod_percent: 60,
      },
    },
    {
      machine: '9',
      active_chelle: { chelle_id: 21, shom_chelle: '2021', hambaft: 'تار دوم', machine: '9' },
      recent_chelles: [{ chelle_id: 21, shom_chelle: '2021', hambaft: 'تار دوم', machine: '9' }],
      last_roll: {
        roll_code: 395, kala_id: 3, kala: 'پارچه دوم', chelle_id: 21, shom_chelle: '2021',
        ham_chelle: 'تار دوم', ham_pod: 'پود دوم', tar_percent: 55, pod_percent: 45,
      },
    },
  ],
  products: [{ id: 2, name: 'پارچه تایر' }, { id: 3, name: 'پارچه دوم' }],
  chelles: [
    { chelle_id: 11, machine: '14', shom_chelle: '2011', hambaft: 'تار نمونه', warp_balance: 425, weft_balance: 280 },
    { chelle_id: 21, machine: '9', shom_chelle: '2021', hambaft: 'تار دوم', warp_balance: 300, weft_balance: 200 },
  ],
  podOptions: [
    { machine: '14', chelle_id: 11, hambaft: 'پود نمونه', yarn: 'نخ', available: 280, selectable: true },
    { machine: '9', chelle_id: 21, hambaft: 'پود دوم', yarn: 'نخ', available: 200, selectable: true },
  ],
  chelleFormulas: configured
    ? [
      { chelle_id: 11, kala_name: 'پارچه تایر', ham_chelle: 'تار نمونه', ham_pod: 'پود نمونه', tar_percent: 40, pod_percent: 60 },
      { chelle_id: 21, kala_name: 'پارچه دوم', ham_chelle: 'تار دوم', ham_pod: 'پود دوم', tar_percent: 55, pod_percent: 45 },
    ]
    : [],
  machineFormulas: [],
});

function createDb(leaseRange, references) {
  let next = leaseRange.next_code;
  const enqueued = [];
  const db = {
    getMeta: vi.fn().mockResolvedValue('2026-12-20T08:00:00Z'),
    getActiveLease: vi.fn(async () => ({
      start_code: leaseRange.start_code,
      end_code: leaseRange.end_code,
      next_code: next,
    })),
    listRolls: vi.fn().mockResolvedValue([]),
    listRefsForMachine: vi.fn(async () => references),
    allocateCodeAndEnqueue: vi.fn(async (payload, expected) => {
      if (next > leaseRange.end_code) return { ok: false, code: 'LEASE_EXHAUSTED', message: 'بازه تمام شد' };
      if (expected != null && Number(expected) !== next) {
        return { ok: false, code: 'LEASE_CHANGED', message: 'کد بعدی تغییر کرد' };
      }
      const code = next;
      next += 1;
      enqueued.push({ code, expected, payload });
      return { ok: true, roll_code: code, client_uuid: `uuid-${code}`, payload };
    }),
  };
  return { db, enqueued };
}

let storage;
function stubEnv({ onLine = false } = {}) {
  storage = new Map([['offline-salon-skip-print', '1']]);
  vi.stubGlobal('window', {
    localStorage: {
      getItem: (key) => (storage.has(key) ? storage.get(key) : null),
      setItem: (key, value) => storage.set(key, value),
      removeItem: (key) => storage.delete(key),
    },
    scrollTo: vi.fn(),
    setInterval: () => 0,
  });
  vi.stubGlobal('navigator', { onLine });
  vi.stubGlobal('document', { createElement: (tag) => new TestNode(tag) });
}

async function openForm(ctx, db, expectedCode = null) {
  const view = createEntryForm(ctx);
  if (expectedCode != null) {
    await vi.waitFor(() => expect(view.element.roles.get('taghe-code').textContent).toBe(expectedCode));
  } else {
    await view.refresh();
  }
  return { view, fields: view.element.elements };
}

beforeEach(() => {
  previewUpdate.mockClear();
  vi.clearAllMocks();
});

afterEach(() => vi.unstubAllGlobals());

describe('planBulkRows', () => {
  it('collects consecutive rows starting at the lease next code and stops at lease end', () => {
    const plan = planBulkRows(book.rows, { start_code: 397, end_code: 400, next_code: 397 });
    expect(plan.ok).toBe(true);
    expect(plan.rows.map((row) => row.code)).toEqual([397, 398, 399, 400]);
    expect(plan.firstCode).toBe(397);
    expect(plan.lastCode).toBe(400);
    expect(plan.blocked).toBeNull();

    const whole = planBulkRows(book.rows, { start_code: 397, end_code: 421, next_code: 397 });
    expect(whole.rows).toHaveLength(25);
    expect(whole.rows[24].code).toBe(421);
  });

  it('stops before the first missing or invalid code and never skips it', () => {
    const sparse = [byCode.get(397), byCode.get(398), byCode.get(400)];
    const gap = planBulkRows(sparse, { start_code: 397, end_code: 421, next_code: 397 });
    expect(gap.rows.map((row) => row.code)).toEqual([397, 398]);
    expect(gap.blocked).toMatchObject({ code: 399, reason: 'missing' });

    const badRow = { ...byCode.get(398), issues: { weight: 'وزن نامعتبر' } };
    const bad = planBulkRows([byCode.get(397), badRow, byCode.get(399)], { start_code: 397, end_code: 421, next_code: 397 });
    expect(bad.rows.map((row) => row.code)).toEqual([397]);
    expect(bad.blocked).toMatchObject({ code: 398, reason: 'invalid', excelRow: badRow.excelRow });

    const firstBad = planBulkRows([badRow], { start_code: 398, end_code: 421, next_code: 398 });
    expect(firstBad.ok).toBe(true);
    expect(firstBad.rows).toEqual([]);
    expect(firstBad.blocked).toMatchObject({ code: 398, reason: 'invalid' });
  });

  it('handles missing rows, missing leases and exhausted leases', () => {
    expect(planBulkRows([], { start_code: 397, end_code: 421, next_code: 397 })).toMatchObject({ ok: false, reason: 'no-rows' });
    expect(planBulkRows(book.rows, null)).toMatchObject({ ok: false, reason: 'no-lease' });
    expect(planBulkRows(book.rows, { start_code: 397, end_code: 421, next_code: 422 })).toMatchObject({ ok: false, reason: 'no-lease' });
    const refused = planBulkRows([byCode.get(398)], { start_code: 397, end_code: 421, next_code: 397 });
    expect(refused.ok).toBe(true);
    expect(refused.rows).toEqual([]);
    expect(refused.blocked).toMatchObject({ code: 397, reason: 'missing' });
  });
});

describe('bulk registration through the entry form pipeline', () => {
  function makeCtx(db, { onLineSync = false } = {}) {
    const ctx = { services: { db }, toast: vi.fn(), refreshShell: vi.fn(), requestSync: vi.fn() };
    if (!onLineSync) vi.stubGlobal('navigator', { onLine: false });
    return ctx;
  }

  it('registers every consecutive row with its own machine refs and clears the form', async () => {
    stubEnv({ onLine: true });
    const references = referencesFor();
    const { db, enqueued } = createDb({ start_code: 397, end_code: 401, next_code: 397 }, references);
    const ctx = makeCtx(db, { onLineSync: true });
    const { view } = await openForm(ctx, db, '397');
    const rows = [
      byCode.get(397),
      rowOf(398, 9, 80, 21),
      byCode.get(400),
      rowOf(399, 14, 71, 22),
      rowOf(401, 9, 81, 23),
    ];

    const result = await view.bulkSubmitExcelRows(rows);

    expect(result.submittedCount).toBe(5);
    expect(result.submitted.map((item) => item.code)).toEqual([397, 398, 399, 400, 401]);
    expect(result.stopped).toMatchObject({ reason: 'lease-exhausted' });
    expect(result.ok).toBe(true);
    expect(enqueued.map((item) => item.code)).toEqual([397, 398, 399, 400, 401]);
    expect(enqueued.map((item) => item.expected)).toEqual([397, 398, 399, 400, 401]);

    const p397 = enqueued[0].payload;
    expect(p397).toMatchObject({
      machine: '14', metr: 70, weight: 20, kala_id: 2, kala: 'پارچه تایر', chelle_id: 11,
      ham_chelle: 'تار نمونه', ham_pod: 'پود نمونه', shom_chelle: '2011',
      tar_percent: 40, pod_percent: 60, formula_confirmed: true, formula_source: 'beam',
    });
    const p398 = enqueued[1].payload;
    expect(p398).toMatchObject({
      machine: '9', metr: 80, weight: 21, kala_id: 3, kala: 'پارچه دوم', chelle_id: 21,
      ham_chelle: 'تار دوم', ham_pod: 'پود دوم', shom_chelle: '2021',
      tar_percent: 55, pod_percent: 45, formula_confirmed: true,
    });
    expect(enqueued[2].payload).toMatchObject({ machine: '14', metr: 71, weight: 22, kala_id: 2, chelle_id: 11, tar_percent: 40, pod_percent: 60 });
    expect(enqueued[3].payload).toMatchObject({ machine: '14', metr: 17, weight: 46144, kala_id: 2, chelle_id: 11 });
    expect(enqueued[4].payload).toMatchObject({ machine: '9', metr: 81, weight: 23, kala_id: 3, chelle_id: 21, tar_percent: 55, pod_percent: 45 });
    expect(db.allocateCodeAndEnqueue).toHaveBeenCalledTimes(5);
    expect(ctx.refreshShell).toHaveBeenCalledTimes(1);
    expect(ctx.requestSync).toHaveBeenCalledWith('enqueue');
    expect(ctx.requestSync).toHaveBeenCalledWith('lease');

      const fields = view.element.elements;
    expect(fields.machine.value).toBe('');
    expect(fields.metr.value).toBe('');
    expect(fields.weight.value).toBe('');
    expect(fields.kala_id.value).toBe('');
    expect(storage.has(DRAFT_KEY)).toBe(false);
  });

  it('skips duplicate copies (first wins) and stops naturally when the file ends', async () => {
    stubEnv();
    const references = referencesFor();
    const { db, enqueued } = createDb({ start_code: 397, end_code: 421, next_code: 397 }, references);
    const ctx = makeCtx(db);
    const { view } = await openForm(ctx, db, '397');
    const rows = [
      rowOf(397, 14, 70, 20, 2),
      { ...rowOf(397, 14, 999, 999, 3), duplicate: true },
      rowOf(398, 14, 71, 21, 4),
    ];

    const result = await view.bulkSubmitExcelRows(rows);

    expect(result.submittedCount).toBe(2);
    expect(result.stopped).toMatchObject({ reason: 'missing', code: 399 });
    expect(result.ok).toBe(true);
    expect(enqueued.map((item) => item.code)).toEqual([397, 398]);
    expect(enqueued[0].payload).toMatchObject({ metr: 70, weight: 20 });
    expect(enqueued[1].payload).toMatchObject({ metr: 71, weight: 21 });
    expect(ctx.requestSync).not.toHaveBeenCalled();
  });

  it('stops at an invalid row instead of shifting later rows to another code', async () => {
    stubEnv();
    const { db, enqueued } = createDb({ start_code: 397, end_code: 401, next_code: 397 }, referencesFor());
    const ctx = makeCtx(db);
    const { view, fields } = await openForm(ctx, db, '397');
    const rows = [
      rowOf(397, 14, 70, 20, 2),
      { ...rowOf(398, 14, 70, 0, 5), issues: { weight: 'وزن نامعتبر' } },
      rowOf(399, 14, 72, 22, 6),
    ];

    const result = await view.bulkSubmitExcelRows(rows);

    expect(result.submittedCount).toBe(1);
    expect(result.ok).toBe(false);
    expect(result.stopped).toMatchObject({ reason: 'invalid', code: 398, excelRow: 5 });
    expect(enqueued.map((item) => item.code)).toEqual([397]);
    expect(fields.metr.value).toBe('');
    expect(db.allocateCodeAndEnqueue).toHaveBeenCalledTimes(1);
  });

  it('stops when the formula needs manual confirmation and registers nothing', async () => {
    stubEnv();
    const { db, enqueued } = createDb({ start_code: 397, end_code: 400, next_code: 397 }, referencesFor({ configured: false }));
    const ctx = makeCtx(db);
    const { view, fields } = await openForm(ctx, db, '397');

    const result = await view.bulkSubmitExcelRows([rowOf(397, 14, 70, 20), rowOf(398, 14, 71, 21)]);

    expect(result.submittedCount).toBe(0);
    expect(result.ok).toBe(false);
    expect(result.stopped).toMatchObject({ reason: 'formula', code: 397 });
    expect(result.stopped.fields).toContain('formula_confirmed');
    expect(enqueued).toEqual([]);
    expect(fields.metr.value).toBe('');
  });

  it('stops with incomplete refs for an unknown machine and registers nothing', async () => {
    stubEnv();
    const { db, enqueued } = createDb({ start_code: 397, end_code: 400, next_code: 397 }, referencesFor());
    const ctx = makeCtx(db);
    const { view } = await openForm(ctx, db, '397');

    const result = await view.bulkSubmitExcelRows([rowOf(397, 99, 70, 20)]);

    expect(result.submittedCount).toBe(0);
    expect(result.stopped).toMatchObject({ reason: 'incomplete', code: 397 });
    expect(enqueued).toEqual([]);
  });

  it('stops if the next code changed in the database before allocation', async () => {
    stubEnv();
    const { db } = createDb({ start_code: 397, end_code: 401, next_code: 397 }, referencesFor());
    db.allocateCodeAndEnqueue = vi.fn(async () => ({ ok: false, code: 'LEASE_CHANGED', message: 'کد طاقه بعدی تغییر کرد' }));
    const ctx = makeCtx(db);
    const { view } = await openForm(ctx, db, '397');

    const result = await view.bulkSubmitExcelRows([rowOf(397, 14, 70, 20), rowOf(398, 14, 71, 21)]);

    expect(result.submittedCount).toBe(0);
    expect(result.ok).toBe(false);
    expect(result.stopped).toMatchObject({ reason: 'lease-changed', code: 397 });
    expect(db.allocateCodeAndEnqueue).toHaveBeenCalledWith(expect.objectContaining({ machine: '14', metr: 70 }), 397);
  });

  it('leaves the existing form draft untouched when no row can be placed', async () => {
    stubEnv();
    const draft = {
      version: 1,
      savedAt: '2026-12-20T08:00:00.000Z',
      fields: {
        machine: '14', kala_id: '2', chelle_id: '11', metr: '55', weight: '12',
        ham_chelle: 'تار نمونه', ham_pod: 'پود نمونه', tar_percent: '40', pod_percent: '60',
      },
    };
    storage.set(DRAFT_KEY, JSON.stringify(draft));

    const exhausted = createDb({ start_code: 397, end_code: 421, next_code: 422 }, referencesFor());
    const ctx = makeCtx(exhausted.db);
    const { view, fields } = await openForm(ctx, exhausted.db);
    expect(fields.metr.value).toBe('55');

    const noLease = await view.bulkSubmitExcelRows([rowOf(397, 14, 70, 20)]);
    expect(noLease.submittedCount).toBe(0);
    expect(noLease.stopped).toMatchObject({ reason: 'no-lease' });
    expect(fields.metr.value).toBe('55');
    expect(storage.has(DRAFT_KEY)).toBe(true);

    const active = createDb({ start_code: 397, end_code: 421, next_code: 397 }, referencesFor());
    const activeCtx = makeCtx(active.db);
    const activeForm = await openForm(activeCtx, active.db, '397');
    const missing = await activeForm.view.bulkSubmitExcelRows([rowOf(398, 14, 70, 20)]);
    expect(missing.submittedCount).toBe(0);
    expect(missing.stopped).toMatchObject({ reason: 'missing', code: 397 });
    expect(activeForm.fields.metr.value).toBe('55');
    expect(activeForm.fields.weight.value).toBe('12');
    expect(storage.has(DRAFT_KEY)).toBe(true);
    expect(active.db.allocateCodeAndEnqueue).not.toHaveBeenCalled();
  });

  it('refuses to run while correcting a rejected roll', async () => {
    stubEnv();
    const { db } = createDb({ start_code: 397, end_code: 421, next_code: 397 }, referencesFor());
    const ctx = makeCtx(db);
    const { view, fields } = await openForm(ctx, db, '397');
    await view.startResubmit({
      client_uuid: 'rejected-396', roll_code: 396, error_code: 'E1', error_message: 'خطا',
      machine: '14', kala_id: 2, chelle_id: 11, shom_chelle: '2011', ham_chelle: 'تار نمونه',
      ham_pod: 'پود نمونه', metr: 55, weight: 12, tar_percent: 40, pod_percent: 60,
    });

    const result = await view.bulkSubmitExcelRows([rowOf(397, 14, 70, 20)]);

    expect(result.submittedCount).toBe(0);
    expect(result.ok).toBe(false);
    expect(result.stopped).toMatchObject({ reason: 'resubmit' });
    expect(db.allocateCodeAndEnqueue).not.toHaveBeenCalled();
    expect(fields.metr.value).toBe('55');
    expect(view.isResubmitting()).toBe(true);
  });
});

describe('excel import tab bulk UI', () => {
  const rows = [byCode.get(397), byCode.get(398), byCode.get(399)].map((row) => ({ ...row }));

  function clickAction(view, action) {
    const listener = view.element.listeners.get('click');
    const actionEl = { getAttribute: (name) => (name === 'data-action' ? action : null) };
    listener({ target: { closest: () => actionEl } });
  }

  function setupView({ resubmitting = false } = {}) {
    const lease = { start_code: 397, end_code: 421, next_code: 397 };
    const db = { getActiveLease: vi.fn(async () => ({ ...lease })) };
    const ctx = {
      services: { db },
      toast: vi.fn(),
      isEntryResubmitting: () => resubmitting,
      bulkSubmitExcelRows: vi.fn(async () => {
        lease.next_code = 400;
        return {
          ok: true, requested: 3, submittedCount: 3, stopped: null,
          submitted: [{ code: 397 }, { code: 398 }, { code: 399 }],
        };
      }),
      applyExcelRow: vi.fn(() => ({ ok: true, knownMachine: true })),
    };
    const view = createExcelImportView(ctx);
    return { view, ctx, db, lease, bulk: () => view.element.roles.get('bulk'), target: () => view.element.roles.get('target') };
  }

  it('shows the planned batch, requires explicit confirmation, and never submits on arm', async () => {
    stubEnv();
    storage.set(EXCEL_STORAGE_KEY, JSON.stringify({ fileName: 'Book1.xlsx', sheetName: '', rows, savedAt: Date.now() }));
    const { view, ctx, bulk, target } = setupView();

    await vi.waitFor(() => expect(bulk().hidden).toBe(false));
    expect(bulk().innerHTML).toContain('ثبت گروهی ۳ طاقه');
    expect(bulk().innerHTML).toContain('کدهای ۳۹۷ تا ۳۹۹');

    clickAction(view, 'bulk-arm');
    expect(bulk().innerHTML).toContain('data-action="bulk-confirm"');
    expect(bulk().innerHTML).toContain('تأیید و ثبت ۳ طاقه');
    expect(ctx.bulkSubmitExcelRows).not.toHaveBeenCalled();

    clickAction(view, 'bulk-cancel');
    expect(bulk().innerHTML).not.toContain('data-action="bulk-confirm"');
    expect(bulk().innerHTML).toContain('data-action="bulk-arm"');
    expect(ctx.bulkSubmitExcelRows).not.toHaveBeenCalled();

    clickAction(view, 'bulk-arm');
    clickAction(view, 'bulk-confirm');
    await vi.waitFor(() => expect(ctx.bulkSubmitExcelRows).toHaveBeenCalledTimes(1));
    expect(ctx.bulkSubmitExcelRows).toHaveBeenCalledWith(rows);
    await vi.waitFor(() => expect(bulk().innerHTML).toContain('۳ طاقه ثبت گروهی شد'));
    expect(bulk().innerHTML).toContain('کدهای ۳۹۷ تا ۳۹۹');
    expect(target().innerHTML).toContain('۴۰۰');
    expect(ctx.toast).toHaveBeenCalledWith(expect.stringContaining('۳ طاقه ثبت گروهی شد'), 'success', 7000);
  });

  it('renders partial completion and the stop reason', async () => {
    stubEnv();
    storage.set(EXCEL_STORAGE_KEY, JSON.stringify({ fileName: 'Book1.xlsx', sheetName: '', rows, savedAt: Date.now() }));
    const { view, ctx, bulk } = setupView();
    ctx.bulkSubmitExcelRows.mockImplementation(async () => ({
      ok: false, requested: 3, submittedCount: 1, stopped: { reason: 'invalid', code: 398, excelRow: 33 },
      submitted: [{ code: 397 }],
    }));

    await vi.waitFor(() => expect(bulk().hidden).toBe(false));
    clickAction(view, 'bulk-arm');
    clickAction(view, 'bulk-confirm');
    await vi.waitFor(() => expect(bulk().innerHTML).toContain('۱ طاقه ثبت گروهی شد'));
    expect(bulk().innerHTML).toContain('کد ۳۹۷');
    expect(bulk().innerHTML).toContain('ادامه انجام نشد');
    expect(bulk().innerHTML).toContain('ردیف کد ۳۹۸ (سطر ۳۳ فایل) مقدار نامعتبر دارد');
    expect(ctx.toast).toHaveBeenCalledWith(expect.stringContaining('ثبت در ادامه متوقف شد'), 'info', 7000);
  });

  it('disables bulk registration while correcting a rejected roll and hides it without a file', async () => {
    stubEnv();
    const empty = setupView();
    await empty.view.refresh();
    expect(empty.bulk().hidden).toBe(true);

    storage.set(EXCEL_STORAGE_KEY, JSON.stringify({ fileName: 'Book1.xlsx', sheetName: '', rows, savedAt: Date.now() }));
    const { view, bulk } = setupView({ resubmitting: true });
    await vi.waitFor(() => expect(bulk().hidden).toBe(false));
    expect(bulk().innerHTML).toContain('در حال اصلاح یک طاقه ردشده هستید');
    expect(bulk().innerHTML).not.toContain('data-action="bulk-arm"');
    expect(toFa(399)).toBe('۳۹۹');
    expect(view.element).toBeTruthy();
  });

  it('tells the operator how many rows await a new lease beyond the current range', async () => {
    stubEnv();
    storage.set(EXCEL_STORAGE_KEY, JSON.stringify({ fileName: 'Book1.xlsx', sheetName: '', rows, savedAt: Date.now() }));
    const db = { getActiveLease: vi.fn(async () => ({ start_code: 397, end_code: 397, next_code: 397 })) };
    const view = createExcelImportView({ services: { db }, toast: vi.fn(), isEntryResubmitting: () => false });
    await vi.waitFor(() => expect(view.element.roles.get('bulk').hidden).toBe(false));
    const markup = view.element.roles.get('bulk').innerHTML;
    expect(markup).toContain('۲ ردیف با کد بزرگ‌تر از ۳۹۷');
    expect(markup).toContain('ثبت گروهی ۱ طاقه');
  });
});
