import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createEntryForm } from '../src/ui/entryForm.js';

const { previewUpdate } = vi.hoisted(() => ({ previewUpdate: vi.fn() }));

vi.mock('../src/ui/labelPreview.js', () => ({
  DEFAULT_LABEL_HEADER: 'بافندگی پرگل',
  createLabelPreview: () => ({ element: {}, update: previewUpdate }),
}));
vi.mock('../src/ui/labelPrint.js', () => ({ printLabel: vi.fn() }));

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

  async emit(name) {
    return this.listeners.get(name)?.({ preventDefault() {} });
  }
}

describe('entry reference refresh', () => {
  let references;
  let lease;
  let db;
  let storage;
  let toast;

  beforeEach(() => {
    previewUpdate.mockClear();
    storage = new Map([['offline-salon-skip-print', '1']]);
    vi.stubGlobal('window', {
      localStorage: {
        getItem: (key) => storage.get(key),
        setItem: (key, value) => storage.set(key, value),
      },
    });
    vi.stubGlobal('navigator', { onLine: false });
    vi.stubGlobal('document', { createElement: (tag) => new TestNode(tag) });
    references = {
      machines: [{ machine: '5' }],
      products: [{ id: 12, name: 'پارچه' }],
      chelles: [{ chelle_id: 20, machine: '5', shom_chelle: '200', hambaft: 'تار قدیمی' }],
      podOptions: [{ machine: '5', chelle_id: 20, hambaft: 'پود' }],
      machineFormulas: [{ machine: '5', tar_percent: 60, pod_percent: 40 }],
    };
    lease = { start_code: 100, end_code: 199, next_code: 100 };
    db = {
      getMeta: vi.fn().mockResolvedValue('2026-12-18T00:00:00Z'),
      getActiveLease: vi.fn(async () => lease),
      listRolls: vi.fn().mockResolvedValue([]),
      listRefsForMachine: vi.fn(async () => references),
      allocateCodeAndEnqueue: vi.fn().mockResolvedValue({ ok: false, code: 'LEASE_EXHAUSTED' }),
    };
    toast = vi.fn();
  });

  afterEach(() => vi.unstubAllGlobals());

  async function openForm({ manualSelection = true } = {}) {
    const view = createEntryForm({ services: { db }, toast });
    await vi.waitFor(() => expect(view.element.roles.get('taghe-code').textContent).toBe('100'));
    const fields = view.element.elements;
    fields.machine.value = '5';
    await fields.machine.emit('change');
    if (manualSelection) {
      fields.kala_id.value = '12';
      await fields.kala_id.emit('change');
      fields.ham_pod.value = 'پود';
      await fields.ham_pod.emit('change');
    }
    return { view, fields };
  }

  function usePreviousRollReferences() {
    references = {
      machines: [{
        machine: '5',
        active_chelle: { chelle_id: 21, shom_chelle: '201', hambaft: 'تار جدید', machine: '5' },
        recent_chelles: [{ chelle_id: 21, shom_chelle: '201', hambaft: 'تار جدید', machine: '5' }],
        last_roll: {
          roll_code: 102, tarikh: '1405/09/27', kala_id: 12, kala: 'پارچه',
          chelle_id: 20, shom_chelle: '200', ham_chelle: 'تار قبلی', ham_pod: 'پود قبلی',
          tar_percent: 65, pod_percent: 35,
        },
      }],
      products: [{ id: 12, name: 'پارچه' }, { id: 13, name: 'پارچه دوم' }],
      chelles: [
        { chelle_id: 21, machine: '5', shom_chelle: '201', hambaft: 'تار جدید', warp_balance: 300, weft_balance: 80 },
        { chelle_id: 20, machine: '5', shom_chelle: '200', hambaft: 'تار قبلی', warp_balance: 250, weft_balance: 120 },
      ],
      /* The latest beam's pod list no longer contains the previous roll's pod. */
      podOptions: [{ machine: '5', chelle_id: 20, hambaft: 'پود جدید', yarn: 'نخ', available: 80, selectable: true }],
      chelleFormulas: [],
      machineFormulas: [{ machine: '5', tar_percent: 60, pod_percent: 40 }],
    };
  }

  it('uses the selected machine when two references share a beam id', async () => {
    references.machines[0].recent_chelles = [{ chelle_id: 20, shom_chelle: '200' }];
    references.chelles.unshift({ chelle_id: 20, machine: '15', shom_chelle: '200', hambaft: 'other', weft_balance: 1 });
    const { fields } = await openForm({ manualSelection: false });
    expect(fields.ham_chelle.value).toBe('تار قدیمی');
  });

  it('auto-fills product, beam, warp, weft and percentages from the previous roll', async () => {
    usePreviousRollReferences();
    const { fields } = await openForm({ manualSelection: false });
    expect(fields.kala_id.value).toBe('12');
    expect(fields.chelle_id.value).toBe('20');
    expect(fields.ham_chelle.value).toBe('تار قبلی');
    expect(fields.ham_pod.value).toBe('پود قبلی');
    expect(fields.tar_percent.value).toBe('65');
    expect(fields.pod_percent.value).toBe('35');
    expect(previewUpdate).toHaveBeenLastCalledWith(
      expect.objectContaining({ shomChelle: '200', hamChelle: 'تار قبلی', hamPod: 'پود قبلی' }),
      expect.any(String)
    );
  });

  it('prefers the current beam when the source has assigned stock since the last roll', async () => {
    usePreviousRollReferences();
    references.podOptions.push({ machine: '5', chelle_id: 21, hambaft: 'فعال', available: 60, selectable: true });
    const { fields } = await openForm({ manualSelection: false });
    expect(fields.chelle_id.value).toBe('21');
    expect(fields.ham_chelle.value).toBe('تار جدید');
    expect(fields.ham_pod.value).not.toBe('پود قبلی');
  });

  it('does not reactivate a depleted previous weft on entry or refresh', async () => {
    usePreviousRollReferences();
    references.podOptions.push({ machine: '5', chelle_id: 20, hambaft: 'پود قبلی', available: 0, selectable: false });
    const { view, fields } = await openForm({ manualSelection: false });
    expect(fields.ham_pod.value).toBe('');
    await view.refresh();
    expect(fields.ham_pod.value).toBe('');
  });

  it('keeps previous-roll auto-fill on refresh and preserves manual percentage edits', async () => {
    usePreviousRollReferences();
    const { view, fields } = await openForm({ manualSelection: false });
    await view.refresh();
    expect(fields.kala_id.value).toBe('12');
    expect(fields.chelle_id.value).toBe('20');
    expect(fields.ham_chelle.value).toBe('تار قبلی');
    expect(fields.ham_pod.value).toBe('پود قبلی');
    expect(fields.tar_percent.value).toBe('65');
    expect(fields.pod_percent.value).toBe('35');

    fields.tar_percent.value = '70';
    await fields.tar_percent.emit('input');
    await view.refresh();
    expect(fields.ham_chelle.value).toBe('تار قبلی');
    expect(fields.ham_pod.value).toBe('پود قبلی');
    expect(fields.tar_percent.value).toBe('70');
    expect(fields.pod_percent.value).toBe('30');
  });

  it('uses previous-roll percentages only while the previous tuple is selected', async () => {
    usePreviousRollReferences();
    const { fields } = await openForm({ manualSelection: false });
    fields.kala_id.value = '13';
    await fields.kala_id.emit('change');
    expect(fields.tar_percent.value).toBe('60');
    expect(fields.pod_percent.value).toBe('40');
  });

  it('drops previous-roll percentages when warp yarn changes', async () => {
    usePreviousRollReferences();
    const { fields } = await openForm({ manualSelection: false });
    fields.ham_chelle.value = 'تار دیگر';
    await fields.ham_chelle.emit('change');
    expect(fields.tar_percent.value).toBe('60');
    expect(fields.pod_percent.value).toBe('40');
  });

  it('prefers a configured beam formula over previous-roll percentages', async () => {
    usePreviousRollReferences();
    references.chelleFormulas = [{
      id: 7, chelle_id: 20, machine: '5', shom_chelle: '200', kala_name: 'پارچه',
      ham_chelle: 'تار قبلی', ham_pod: 'پود قبلی', tar_percent: 75, pod_percent: 25,
      updated_at: '2026-12-18T00:00:00Z',
    }];
    const { fields } = await openForm({ manualSelection: false });
    expect(fields.chelle_id.value).toBe('20');
    expect(fields.ham_chelle.value).toBe('تار قبلی');
    expect(fields.ham_pod.value).toBe('پود قبلی');
    expect(fields.tar_percent.value).toBe('75');
    expect(fields.pod_percent.value).toBe('25');
  });

  it('loads and persists the skip-print preference', async () => {
    const { fields } = await openForm();
    expect(fields.skip_print.checked).toBe(true);
    fields.skip_print.checked = false;
    await fields.skip_print.emit('change');
    expect(storage.get('offline-salon-skip-print')).toBe('0');
  });

  it('refreshes selected beam, warp and formula while preserving the draft values', async () => {
    const { view, fields } = await openForm();
    fields.metr.value = '120';
    fields.weight.value = '30';
    references.chelles[0] = { ...references.chelles[0], shom_chelle: '201', hambaft: 'تار جدید' };
    references.machineFormulas[0] = { machine: '5', tar_percent: 70, pod_percent: 30 };
    await view.refresh();
    expect(fields.ham_chelle.value).toBe('تار جدید');
    expect(fields.ham_pod.value).toBe('پود');
    expect(fields.tar_percent.value).toBe('70');
    expect(fields.pod_percent.value).toBe('30');
    expect(fields.metr.value).toBe('120');
    expect(fields.weight.value).toBe('30');
    expect(previewUpdate).toHaveBeenLastCalledWith(expect.objectContaining({ shomChelle: '201', hamChelle: 'تار جدید' }), expect.any(String));
  });

  it('preserves manual warp and percentage edits for the same beam', async () => {
    const { view, fields } = await openForm();
    fields.ham_chelle.value = 'تار دستی';
    await fields.ham_chelle.emit('input');
    fields.tar_percent.value = '65';
    await fields.tar_percent.emit('input');
    references.chelles[0] = { ...references.chelles[0], hambaft: 'تار جدید' };
    references.machineFormulas[0] = { machine: '5', tar_percent: 70, pod_percent: 30 };
    await view.refresh();
    expect(fields.ham_chelle.value).toBe('تار دستی');
    expect(fields.tar_percent.value).toBe('65');
    expect(fields.pod_percent.value).toBe('35');
  });

  it('removes an unavailable selected beam instead of retaining stale references', async () => {
    const { view, fields } = await openForm();
    references.chelles = [];
    references.podOptions = [];
    await view.refresh();
    expect(fields.chelle_id.value).toBe('');
    expect(fields.ham_chelle.value).toBe('');
    expect(fields.ham_pod.value).toBe('');
    expect(previewUpdate).toHaveBeenLastCalledWith(expect.objectContaining({ shomChelle: '' }), expect.any(String));
  });

  it('shows an exhausted-lease message and handles rejected allocation without ReferenceError', async () => {
    const { view, fields } = await openForm();
    lease = { ...lease, next_code: 200 };
    await view.refresh();
    expect(view.element.roles.get('taghe-hint').textContent).toContain('بازه کد طاقه تمام شده');
    expect(view.element.roles.get('error').textContent).toBe('');
    fields.metr.value = '120';
    fields.weight.value = '30';
    fields.formula_confirmed.checked = true;
    await view.element.roles.get('form').emit('submit');
    expect(db.allocateCodeAndEnqueue).toHaveBeenCalledOnce();
    expect(view.element.roles.get('error').textContent).toContain('بازه کد طاقه تمام شده');
    expect(toast).toHaveBeenCalledWith(expect.stringContaining('بازه کد طاقه تمام شده'), 'error', 8000);
  });

  it('accepts Persian digits in numeric fields and refreshes the label preview while typing', async () => {
    const { view, fields } = await openForm();
    previewUpdate.mockClear();
    fields.metr.value = '۱۲۵٫۵';
    await fields.metr.emit('input');
    expect(previewUpdate).toHaveBeenLastCalledWith(expect.objectContaining({ metr: '۱۲۵٫۵' }), expect.any(String));
    fields.weight.value = '۳۰٫۲۵';
    await fields.weight.emit('input');
    expect(previewUpdate).toHaveBeenLastCalledWith(expect.objectContaining({ weight: '۳۰٫۲۵' }), expect.any(String));

    fields.tar_percent.value = '۶۵';
    await fields.tar_percent.emit('input');
    expect(fields.pod_percent.value).toBe('35');

    db.allocateCodeAndEnqueue.mockResolvedValueOnce({ ok: true, roll_code: 100 });
    await view.element.roles.get('form').emit('submit');
    expect(db.allocateCodeAndEnqueue).toHaveBeenCalledWith(
      expect.objectContaining({ metr: 125.5, weight: 30.25, tar_percent: 65, pod_percent: 35 })
    );
  });

  it('focuses the error box and marks invalid fields on validation failure', async () => {
    const { view, fields } = await openForm();
    await view.element.roles.get('form').emit('submit');
    expect(db.allocateCodeAndEnqueue).not.toHaveBeenCalled();
    const errorBox = view.element.roles.get('error');
    expect(errorBox.textContent).toContain('متراژ');
    expect(errorBox.textContent).toContain('وزن');
    expect(errorBox.focused).toBe(true);
    expect(fields.metr.attrs['aria-invalid']).toBe('true');
    expect(fields.metr.attrs['aria-describedby']).toBe('entry-error');
    expect(fields.weight.attrs['aria-invalid']).toBe('true');
    expect(fields.machine.attrs['aria-invalid']).toBeUndefined();

    fields.metr.value = '120';
    fields.weight.value = '30';
    db.allocateCodeAndEnqueue.mockResolvedValueOnce({ ok: true, roll_code: 100 });
    await view.element.roles.get('form').emit('submit');
    expect(fields.metr.attrs['aria-invalid']).toBeUndefined();
    expect(fields.metr.attrs['aria-describedby']).toBeUndefined();
  });

  it('autosaves a partially typed roll and restores it after reopening the app', async () => {
    const { view, fields } = await openForm();
    fields.metr.value = '120';
    fields.weight.value = '30';
    fields.tar_percent.value = '65';
    await fields.tar_percent.emit('input');
    await view.element.roles.get('form').emit('input');

    const saved = JSON.parse(storage.get('offline-salon-entry-draft-v1'));
    expect(saved.fields).toMatchObject({
      machine: '5', kala_id: '12', chelle_id: '20', metr: '120', weight: '30',
      ham_pod: 'پود', tar_percent: '65', pod_percent: '35',
    });

    const second = createEntryForm({ services: { db }, toast });
    await vi.waitFor(() => expect(second.element.elements.metr.value).toBe('120'));
    const restored = second.element.elements;
    expect(restored.machine.value).toBe('5');
    expect(restored.kala_id.value).toBe('12');
    expect(restored.chelle_id.value).toBe('20');
    expect(restored.weight.value).toBe('30');
    expect(restored.tar_percent.value).toBe('65');
    expect(restored.pod_percent.value).toBe('35');
    expect(restored.ham_chelle.value).toBe('تار قدیمی');
    expect(restored.ham_pod.value).toBe('پود');
  });

  it('shows the rejection reason and guidance while correcting a rejected roll', async () => {
    const { view } = await openForm();
    db.resubmitRejected = vi.fn().mockResolvedValue({ ok: true, roll_code: 205 });
    await view.startResubmit({
      client_uuid: 'uuid-205', roll_code: 205, machine: '5', kala_id: 12, kala: 'پارچه',
      metr: 100, weight: 40, ham_chelle: 'تار قدیمی', shom_chelle: '200', ham_pod: 'پود',
      chelle_id: 20, tar_percent: 60, pod_percent: 40,
      error_code: 'STOCK_INSUFFICIENT', error_message: 'موجودی نخ پود کافی نیست',
    });
    expect(view.element.roles.get('resubmit-banner').hidden).toBe(false);
    const bannerText = view.element.roles.get('resubmit-text').textContent;
    expect(bannerText).toContain('205');
    expect(bannerText).toContain('موجودی نخ پود کافی نیست');
    expect(bannerText).toContain('سرپرست');
    expect(view.element.roles.get('submit').textContent).toBe('ثبت اصلاح و ارسال مجدد');

    await view.element.roles.get('form').emit('submit');
    expect(db.resubmitRejected).toHaveBeenCalledWith(
      'uuid-205',
      expect.objectContaining({ formula_source: 'manual', formula_confirmed: true, tar_percent: 60, pod_percent: 40 })
    );
    expect(view.element.roles.get('resubmit-banner').hidden).toBe(true);
  });

  it('auto-refreshes references when a machine number is entered and updates the weft hambaft', async () => {
    vi.stubGlobal('navigator', { onLine: true });
    const freshReferences = {
      machines: [{
        machine: '6',
        active_chelle: { chelle_id: 30, shom_chelle: '300', hambaft: 'تار جدید', machine: '6' },
        last_roll: {
          roll_code: 150, tarikh: '1405/09/28', kala_id: 13, kala: 'پارچه دوم',
          chelle_id: 30, shom_chelle: '300', ham_chelle: 'تار جدید', ham_pod: 'پود تازه',
          tar_percent: 70, pod_percent: 30,
        },
      }],
      products: [{ id: 12, name: 'پارچه' }, { id: 13, name: 'پارچه دوم' }],
      chelles: [{ chelle_id: 30, machine: '6', shom_chelle: '300', hambaft: 'تار جدید' }],
      podOptions: [{ machine: '6', chelle_id: 30, hambaft: 'پود تازه', yarn: 'نخ', available: 90, selectable: true }],
      chelleFormulas: [],
      machineFormulas: [],
    };
    const sync = {
      refreshBootstrap: vi.fn(async () => {
        references = freshReferences;
        return true;
      }),
    };
    const view = createEntryForm({ services: { db, sync }, toast });
    await vi.waitFor(() => expect(view.element.roles.get('taghe-code').textContent).toBe('100'));
    const fields = view.element.elements;
    fields.metr.value = '120';
    fields.weight.value = '40';
    fields.machine.value = '6';
    await fields.machine.emit('change');

    expect(sync.refreshBootstrap).toHaveBeenCalledTimes(1);
    await vi.waitFor(() => expect(fields.ham_pod.value).toBe('پود تازه'));
    expect(fields.kala_id.value).toBe('13');
    expect(fields.chelle_id.value).toBe('30');
    expect(fields.ham_chelle.value).toBe('تار جدید');
    expect(fields.tar_percent.value).toBe('70');
    expect(fields.pod_percent.value).toBe('30');
    expect(fields.metr.value).toBe('120');
    expect(fields.weight.value).toBe('40');
  });

  it('keeps local references without fetching when offline', async () => {
    usePreviousRollReferences();
    const sync = { refreshBootstrap: vi.fn().mockResolvedValue(true) };
    const view = createEntryForm({ services: { db, sync }, toast });
    await vi.waitFor(() => expect(view.element.roles.get('taghe-code').textContent).toBe('100'));
    const fields = view.element.elements;
    fields.machine.value = '5';
    await fields.machine.emit('change');
    await Promise.resolve();
    expect(sync.refreshBootstrap).not.toHaveBeenCalled();
    expect(fields.ham_pod.value).toBe('پود قبلی');
  });

  it('does not overwrite manual selections when the machine refresh finishes later', async () => {
    vi.stubGlobal('navigator', { onLine: true });
    usePreviousRollReferences();
    let release;
    const sync = {
      refreshBootstrap: vi.fn(() => new Promise((resolve) => { release = resolve; })),
    };
    const view = createEntryForm({ services: { db, sync }, toast });
    await vi.waitFor(() => expect(view.element.roles.get('taghe-code').textContent).toBe('100'));
    const fields = view.element.elements;
    fields.machine.value = '5';
    await fields.machine.emit('change');
    await vi.waitFor(() => expect(sync.refreshBootstrap).toHaveBeenCalledTimes(1));

    fields.ham_pod.value = 'پود جدید';
    await fields.ham_pod.emit('change');
    references = {
      ...references,
      machines: [{
        ...references.machines[0],
        last_roll: { ...references.machines[0].last_roll, ham_pod: 'پود تازه', tar_percent: 70, pod_percent: 30 },
      }],
      podOptions: [
        { machine: '5', chelle_id: 20, hambaft: 'پود جدید', yarn: 'نخ', available: 80, selectable: true },
        { machine: '5', chelle_id: 20, hambaft: 'پود تازه', yarn: 'نخ', available: 60, selectable: true },
      ],
    };
    release(true);
    await vi.waitFor(() => expect(db.listRefsForMachine.mock.calls.length).toBeGreaterThanOrEqual(2));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(fields.ham_pod.value).toBe('پود جدید');
    expect(fields.kala_id.value).toBe('12');
    expect(fields.chelle_id.value).toBe('20');
  });
});
