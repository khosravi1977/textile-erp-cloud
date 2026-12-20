import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { parseWorkbook, parseNumber, fmtNumber, faNum, toFa, faToEn } from '../src/domain/xlsx.js';
import { nextCodeFromLease, findTargetIndex, rowIsInvalid, EXCEL_STORAGE_KEY } from '../src/ui/excelImportView.js';
import { createEntryForm } from '../src/ui/entryForm.js';
import { DRAFT_KEY } from '../src/ui/entryDraft.js';

const { previewUpdate } = vi.hoisted(() => ({ previewUpdate: vi.fn() }));

vi.mock('../src/ui/labelPreview.js', () => ({
  DEFAULT_LABEL_HEADER: 'بافندگی پرگل',
  createLabelPreview: () => ({ element: {}, update: previewUpdate }),
}));
vi.mock('../src/ui/labelPrint.js', () => ({ printLabel: vi.fn() }));

const fixture = (name) => new Uint8Array(readFileSync(resolve(import.meta.dirname, 'fixtures/excel', name)));

/* Minimal DOM double mirroring tests/entry-refresh.test.js. */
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
    this.classList = { toggle: vi.fn() };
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
    for (const match of markup.matchAll(/<(\w+)\b([^>]*)>/g)) {
      const node = new TestNode(match[1]);
      const role = /data-role="([^"]+)"/.exec(match[2]);
      const name = /\bname="([^"]+)"/.exec(match[2]);
      if (role) this.roles.set(role[1], node);
      if (name) this.elements[name[1]] = node;
    }
    const form = this.roles.get('form');
    if (form) form.elements = this.elements;
  }

  querySelector(selector) {
    const role = /data-role="([^"]+)"/.exec(selector);
    if (role) return this.roles.get(role[1]);
    return new TestNode();
  }

  appendChild(node) {
    this.children.push(node);
  }

  addEventListener(name, listener) {
    this.listeners.set(name, listener);
  }
}

describe('xlsx number helpers', () => {
  it('parses Persian/Arabic digits, decimal and thousands separators', () => {
    expect(parseNumber('150')).toBe(150);
    expect(parseNumber('۹')).toBe(9);
    expect(parseNumber('۲۰/۹')).toBe(20.9);
    expect(parseNumber('۲۲/۵')).toBe(22.5);
    expect(parseNumber('۲۰٫۹')).toBe(20.9);
    expect(parseNumber('4,611')).toBe(4611);
    expect(parseNumber('۱۲۳۴۵۶')).toBe(123456);
    expect(parseNumber('  70  ')).toBe(70);
    expect(parseNumber('')).toBeNull();
    expect(parseNumber('سلام')).toBeNull();
    expect(parseNumber('12/3/4')).toBeNull();
    expect(parseNumber(null)).toBeNull();
    expect(parseNumber(undefined)).toBeNull();
  });

  it('formats plain form values and Persian display values', () => {
    expect(fmtNumber(20.9)).toBe('20.9');
    expect(fmtNumber(70)).toBe('70');
    expect(fmtNumber(46147)).toBe('46147');
    expect(faNum(20.9)).toBe('۲۰٫۹');
    expect(toFa(397)).toBe('۳۹۷');
    expect(faToEn('۳۹۷')).toBe('397');
  });
});

describe('xlsx workbook parser', () => {
  it('reads the real Book1.xlsx sheet (A کد, B متراژ, C ماشین, D وزن)', () => {
    const wb = parseWorkbook(fixture('Book1.xlsx'));
    expect(wb.rows).toHaveLength(84);
    expect(wb.skipped).toBe(1); /* header row in row 1 has no numeric code */
    const byCode = new Map(wb.rows.map((row) => [row.code, row]));

    expect(byCode.get(365)).toMatchObject({ metr: 150, machine: 9, weight: 20.9 });
    expect(byCode.get(365).issues).toEqual({});
    expect(byCode.get(366).weight).toBe(22.5);
    expect(byCode.get(367)).toMatchObject({ metr: 70, machine: 13, weight: 20 });
    expect(byCode.get(397)).toMatchObject({ metr: 70, machine: 14, weight: 20 });
    expect(byCode.get(448)).toMatchObject({ metr: 150, machine: 11, weight: 21 });

    /* Large weights are flagged, never altered. */
    expect(byCode.get(383)).toMatchObject({ weight: 46147, issues: { weightLarge: true } });
    expect(byCode.get(400)).toMatchObject({ metr: 17, machine: 14, weight: 46144, issues: { weightLarge: true } });

    expect(wb.rows[0].excelRow).toBe(2);
    expect(wb.rows[83].excelRow).toBe(85);
    expect(wb.rows.every((row, index) => row.code === 365 + index)).toBe(true);
    expect(wb.rows.some((row) => rowIsInvalid(row))).toBe(false);
    expect(wb.rows.some((row) => row.duplicate)).toBe(false);
  });

  it('keeps inline strings, shared strings and marks duplicate codes (first wins)', () => {
    const wb = parseWorkbook(fixture('inline_and_text.xlsx'));
    expect(wb.sheetName).toBe('داده');
    expect(wb.rows.length).toBeGreaterThanOrEqual(3);
    const r365 = wb.rows.find((row) => row.code === 365);
    expect(r365).toMatchObject({ metr: 150, machine: 9, weight: 20.9 });
    const dup = wb.rows.filter((row) => row.code === 365);
    expect(dup).toHaveLength(2);
    expect(dup[0].duplicate).toBeUndefined();
    expect(dup[1].duplicate).toBe(true);
    expect(findTargetIndex(wb.rows, 365)).toBe(wb.rows.indexOf(dup[0]));
  });

  it('flags invalid values, skips non-numeric codes and preserves sparse row numbers', () => {
    const wb = parseWorkbook(fixture('edge_cases.xlsx'));
    const ok = wb.rows.find((row) => row.code === 501);
    expect(ok).toMatchObject({ metr: 70.5, machine: 13, weight: 22.5 });
    expect(rowIsInvalid(ok)).toBe(false);

    const bad = wb.rows.find((row) => row.code === 502);
    expect(bad.issues.weight).toBeTruthy();
    expect(bad.issues.metr).toBeUndefined();
    expect(bad.issues.machine).toBeUndefined();
    expect(rowIsInvalid(bad)).toBe(true);

    expect(wb.rows.some((row) => row.code === 503)).toBe(false);

    const big = wb.rows.find((row) => row.code === 504);
    expect(big.weight).toBe(46147);
    expect(big.issues.weightLarge).toBe(true);

    const far = wb.rows.find((row) => row.code === 505);
    expect(far.excelRow).toBe(20);
    expect(far.metr).toBe(80);
  });

  it('rejects files that are not valid xlsx archives', () => {
    expect(() => parseWorkbook(new Uint8Array([1, 2, 3, 4]))).toThrow();
  });

  it('parses a large workbook quickly', () => {
    const started = performance.now();
    const wb = parseWorkbook(fixture('large.xlsx'));
    const elapsed = performance.now() - started;
    expect(wb.rows.length).toBeGreaterThan(1000);
    expect(wb.rows.every((row) => Number.isInteger(row.code))).toBe(true);
    expect(elapsed).toBeLessThan(2000);
  });
});

describe('excel tab helpers', () => {
  it('derives the next roll code from the active lease only while codes remain', () => {
    expect(nextCodeFromLease(null)).toBeNull();
    expect(nextCodeFromLease({ start_code: 397, end_code: 421, next_code: 397 })).toBe(397);
    expect(nextCodeFromLease({ start_code: 397, end_code: 421, next_code: 421 })).toBe(421);
    expect(nextCodeFromLease({ start_code: 397, end_code: 421, next_code: 422 })).toBeNull();
    expect(nextCodeFromLease({ next_code: 0, end_code: 421 })).toBeNull();
  });

  it('finds the first non-duplicate row matching the next code', () => {
    const rows = [
      { code: 8, duplicate: true },
      { code: 9 },
      { code: 10 },
      { code: 9, duplicate: true },
    ];
    expect(findTargetIndex(rows, 9)).toBe(1);
    expect(findTargetIndex(rows, 8)).toBe(-1);
    expect(findTargetIndex(rows, 12)).toBe(-1);
    expect(findTargetIndex(rows, null)).toBe(-1);
    expect(EXCEL_STORAGE_KEY).toBe('offline-salon-excel-import-v1');
  });
});

describe('entry form applyExcelRow', () => {
  let storage;
  let db;
  let toast;
  let references;

  beforeEach(() => {
    previewUpdate.mockClear();
    storage = new Map([['offline-salon-skip-print', '1']]);
    vi.stubGlobal('window', {
      localStorage: {
        getItem: (key) => (storage.has(key) ? storage.get(key) : null),
        setItem: (key, value) => storage.set(key, value),
        removeItem: (key) => storage.delete(key),
      },
    });
    vi.stubGlobal('navigator', { onLine: false });
    vi.stubGlobal('document', { createElement: (tag) => new TestNode(tag) });
    references = {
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
      ],
      products: [{ id: 2, name: 'پارچه تایر' }],
      chelles: [{ chelle_id: 11, machine: '14', shom_chelle: '2011', hambaft: 'تار نمونه', warp_balance: 425, weft_balance: 280 }],
      podOptions: [{ machine: '14', chelle_id: 11, hambaft: 'پود نمونه', yarn: 'نخ', available: 280, selectable: true }],
      chelleFormulas: [],
      machineFormulas: [{ machine: '14', tar_percent: 40, pod_percent: 60 }],
    };
    db = {
      getMeta: vi.fn().mockResolvedValue('2026-12-20T08:00:00Z'),
      getActiveLease: vi.fn(async () => ({ start_code: 397, end_code: 421, next_code: 397 })),
      listRolls: vi.fn().mockResolvedValue([]),
      listRefsForMachine: vi.fn(async () => references),
      allocateCodeAndEnqueue: vi.fn().mockResolvedValue({ ok: false, code: 'LEASE_EXHAUSTED' }),
    };
    toast = vi.fn();
  });

  afterEach(() => vi.unstubAllGlobals());

  async function openForm() {
    const view = createEntryForm({ services: { db }, toast });
    await vi.waitFor(() => expect(view.element.roles.get('taghe-code').textContent).toBe('397'));
    return { view, fields: view.element.elements };
  }

  it('places Book1 row 397 into the form through the normal machine logic and persists the draft', async () => {
    const wb = parseWorkbook(fixture('Book1.xlsx'));
    const row = wb.rows.find((item) => item.code === 397);
    const { view, fields } = await openForm();

    const result = view.applyExcelRow(row);
    expect(result).toEqual({ ok: true, machine: '14', knownMachine: true });

    expect(fields.machine.value).toBe('14');
    expect(fields.metr.value).toBe('70');
    expect(fields.weight.value).toBe('20');
    expect(fields.kala_id.value).toBe('2');
    expect(fields.chelle_id.value).toBe('11');
    expect(fields.ham_chelle.value).toBe('تار نمونه');
    expect(fields.ham_pod.value).toBe('پود نمونه');
    expect(fields.tar_percent.value).toBe('40');
    expect(fields.pod_percent.value).toBe('60');

    expect(previewUpdate).toHaveBeenLastCalledWith(
      expect.objectContaining({ id: 397, metr: '70', weight: '20', hamChelle: 'تار نمونه', hamPod: 'پود نمونه', shomChelle: '2011' }),
      expect.any(String)
    );

    const draft = JSON.parse(storage.get(DRAFT_KEY));
    expect(draft.fields).toMatchObject({ machine: '14', metr: '70', weight: '20', kala_id: '2', chelle_id: '11', tar_percent: '40', pod_percent: '60' });
    expect(db.allocateCodeAndEnqueue).not.toHaveBeenCalled();
  });

  it('overwrites previous metr/weight and keeps them after a refresh', async () => {
    const wb = parseWorkbook(fixture('Book1.xlsx'));
    const { view, fields } = await openForm();
    fields.metr.value = '11';
    fields.weight.value = '2';

    view.applyExcelRow(wb.rows.find((item) => item.code === 397));
    await view.refresh();

    expect(fields.machine.value).toBe('14');
    expect(fields.kala_id.value).toBe('2');
    expect(fields.chelle_id.value).toBe('11');
    expect(fields.tar_percent.value).toBe('40');
    expect(fields.pod_percent.value).toBe('60');
    expect(fields.metr.value).toBe('70');
    expect(fields.weight.value).toBe('20');
  });

  it('keeps large weights unchanged (Book1 row 400 → 46144 kg)', async () => {
    const wb = parseWorkbook(fixture('Book1.xlsx'));
    const row = wb.rows.find((item) => item.code === 400);
    const { view, fields } = await openForm();

    const result = view.applyExcelRow(row);
    expect(result.ok).toBe(true);
    expect(fields.metr.value).toBe('17');
    expect(fields.weight.value).toBe('46144');
  });

  it('rejects rows with invalid metr / machine / weight without touching the form', async () => {
    const { view, fields } = await openForm();
    fields.metr.value = '55';

    expect(view.applyExcelRow({ code: 397, machine: 14, metr: 0, weight: 20 })).toEqual({ ok: false, reason: 'invalid' });
    expect(view.applyExcelRow({ code: 397, machine: 14, metr: 70, weight: 0 })).toEqual({ ok: false, reason: 'invalid' });
    expect(view.applyExcelRow({ code: 397, machine: 14.5, metr: 70, weight: 20 })).toEqual({ ok: false, reason: 'invalid' });
    expect(view.applyExcelRow({ code: 397, machine: -1, metr: 70, weight: 20 })).toEqual({ ok: false, reason: 'invalid' });
    expect(view.applyExcelRow(null)).toEqual({ ok: false, reason: 'invalid' });

    expect(fields.metr.value).toBe('55');
    expect(fields.machine.value).toBe('');
    expect(storage.has(DRAFT_KEY)).toBe(false);
  });

  it('reports an unknown machine but still fills metr and weight', async () => {
    const { view, fields } = await openForm();
    const result = view.applyExcelRow({ code: 450, machine: 99, metr: 151.5, weight: 23 });
    expect(result).toEqual({ ok: true, machine: '99', knownMachine: false });
    expect(fields.machine.value).toBe('99');
    expect(fields.metr.value).toBe('151.5');
    expect(fields.weight.value).toBe('23');
  });

  it('blocks loading a row while correcting a rejected roll', async () => {
    const wb = parseWorkbook(fixture('Book1.xlsx'));
    const row = wb.rows.find((item) => item.code === 397);
    const { view, fields } = await openForm();

    await view.startResubmit({
      client_uuid: 'rejected-396', roll_code: 396, error_code: 'E1', error_message: 'خطا',
      machine: '14', kala_id: 2, chelle_id: 11, shom_chelle: '2011', ham_chelle: 'تار نمونه',
      ham_pod: 'پود نمونه', metr: 55, weight: 12, tar_percent: 40, pod_percent: 60,
    });
    expect(view.isResubmitting()).toBe(true);
    expect(fields.metr.value).toBe('55');

    expect(view.applyExcelRow(row)).toEqual({ ok: false, reason: 'resubmit' });
    expect(fields.metr.value).toBe('55');
    expect(fields.weight.value).toBe('12');
    expect(fields.machine.value).toBe('14');
    expect(db.allocateCodeAndEnqueue).not.toHaveBeenCalled();
  });
});
