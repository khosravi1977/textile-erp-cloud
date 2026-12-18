import { describe, expect, it, vi } from 'vitest';
import {
  DRAFT_KEY,
  readEntryDraft,
  writeEntryDraft,
  clearEntryDraft,
  draftFieldsFromForm,
  restoreEntryDraft,
} from '../src/ui/entryDraft.js';

function memoryStorage() {
  const map = new Map();
  return {
    map,
    getItem: (key) => (map.has(key) ? map.get(key) : null),
    setItem: (key, value) => map.set(key, String(value)),
    removeItem: (key) => map.delete(key),
  };
}

describe('entry form draft autosave', () => {
  it('round-trips only draft fields and clears empty drafts', () => {
    const storage = memoryStorage();
    expect(writeEntryDraft({ machine: '5', metr: '۱۲۰', weight: '30', stray: 'x' }, storage)).toBe(true);
    expect(JSON.parse(storage.getItem(DRAFT_KEY)).fields).toEqual({ machine: '5', metr: '۱۲۰', weight: '30' });
    expect(readEntryDraft(storage)).toMatchObject({ fields: { machine: '5', metr: '۱۲۰', weight: '30' } });
    expect(readEntryDraft(storage).savedAt).toEqual(expect.any(String));

    expect(writeEntryDraft({ machine: '', metr: '   ' }, storage)).toBe(false);
    expect(storage.getItem(DRAFT_KEY)).toBeNull();
    expect(readEntryDraft(storage)).toBeNull();
  });

  it('ignores corrupt or unavailable storage', () => {
    const storage = memoryStorage();
    storage.setItem(DRAFT_KEY, '{not json');
    expect(readEntryDraft(storage)).toBeNull();
    expect(readEntryDraft(null)).toBeNull();
    expect(writeEntryDraft({ machine: '5' }, null)).toBe(false);

    const throwing = {
      getItem: vi.fn(() => {
        throw new Error('blocked');
      }),
      setItem: vi.fn(() => {
        throw new Error('quota');
      }),
      removeItem: vi.fn(),
    };
    expect(readEntryDraft(throwing)).toBeNull();
    expect(writeEntryDraft({ machine: '5' }, throwing)).toBe(false);
    expect(() => clearEntryDraft(throwing)).not.toThrow();
  });

  it('reads current field values into draft fields', () => {
    const fields = {
      machineInput: { value: '5' },
      kalaSelect: { value: '12' },
      chelleSelect: { value: '20' },
      metrInput: { value: '120' },
      weightInput: { value: '30.5' },
      hamChelleInput: { value: 'تار' },
      podSelect: { value: 'پود' },
      tarInput: { value: '65' },
      podInput: { value: '35' },
    };
    expect(draftFieldsFromForm(fields)).toEqual({
      machine: '5',
      kala_id: '12',
      chelle_id: '20',
      metr: '120',
      weight: '30.5',
      ham_chelle: 'تار',
      ham_pod: 'پود',
      tar_percent: '65',
      pod_percent: '35',
    });
  });

  it('restores a matching draft on top of fresh reference data', () => {
    const chelle = { id: 20, shom: '200', hambaft: 'تار قبلی' };
    const fields = {
      machineInput: { value: '' },
      kalaSelect: { value: '' },
      chelleSelect: { value: '' },
      hamChelleInput: { value: '' },
      metrInput: { value: '' },
      weightInput: { value: '' },
      tarInput: { value: '50' },
      podInput: { value: '50' },
      podSelect: { value: '' },
    };
    const state = {
      machine: '',
      machineChelles: [chelle],
      products: [{ id: 12, name: 'پارچه' }],
      podOptionsForChelle: [],
      chelle: null,
      chelleId: 0,
      shom: '',
      manual: false,
      formula: { tar_percent: 50, pod_percent: 50, source: 'machine_default', configured: false },
    };
    const applyMachine = vi.fn((machine) => {
      state.machine = machine;
    });
    const selectChelle = vi.fn((chosen) => {
      state.chelle = chosen;
      state.chelleId = chosen.id;
      state.shom = chosen.shom;
      fields.chelleSelect.value = String(chosen.id);
      fields.hamChelleInput.value = chosen.hambaft;
      state.podOptionsForChelle = [{ hambaft: 'پود', selectable: true }];
    });
    const buildPodOptions = vi.fn((machine, chelleId) => {
      state.podOptionsForChelle = [{ hambaft: 'پود', selectable: true }];
    });
    const restore = restoreEntryDraft({
      draft: {
        fields: {
          machine: '5',
          kala_id: '12',
          chelle_id: '20',
          metr: '۱۲۰٫۵',
          weight: '۳۰',
          ham_chelle: 'تار دستی',
          ham_pod: 'پود',
          tar_percent: '۶۵',
          pod_percent: '۳۵',
        },
      },
      fields,
      state,
      applyMachine,
      selectChelle,
      buildPodOptions,
      updateFormulaNote: vi.fn(),
      updatePreview: vi.fn(),
      updateStock: vi.fn(),
      updateTagheCard: vi.fn(),
    });

    expect(restore).toBe(true);
    expect(applyMachine).toHaveBeenCalledWith('5');
    expect(selectChelle).toHaveBeenCalledWith(chelle);
    expect(buildPodOptions).not.toHaveBeenCalled();
    expect(fields.kalaSelect.value).toBe('12');
    expect(fields.chelleSelect.value).toBe('20');
    expect(fields.hamChelleInput.value).toBe('تار دستی');
    expect(fields.podSelect.value).toBe('پود');
    expect(fields.metrInput.value).toBe('۱۲۰٫۵');
    expect(fields.weightInput.value).toBe('۳۰');
    expect(fields.tarInput.value).toBe('۶۵');
    expect(fields.podInput.value).toBe('۳۵');
    expect(state.manual).toBe(true);
    expect(state.formula).toEqual({ tar_percent: 65, pod_percent: 35, source: 'manual', configured: true });
  });

  it('drops draft selections that no longer exist in the snapshot', () => {
    const fields = {
      machineInput: { value: '' },
      kalaSelect: { value: '12' },
      chelleSelect: { value: '20' },
      hamChelleInput: { value: 'تار قبلی' },
      metrInput: { value: '' },
      weightInput: { value: '' },
      tarInput: { value: '' },
      podInput: { value: '' },
      podSelect: { value: 'پود قدیمی' },
    };
    const schema = {
      machineChelles: [{ id: 21, shom: '201', hambaft: 'تار جدید' }],
      products: [{ id: 12, name: 'پارچه' }],
      podOptionsForChelle: [{ hambaft: 'پود جدید', selectable: true }],
    };
    const state = {
      machine: '',
      products: schema.products,
      machineChelles: schema.machineChelles,
      podOptionsForChelle: [],
      chelle: null,
      chelleId: 0,
      shom: '',
      manual: false,
      formula: { tar_percent: 50, pod_percent: 50, source: 'machine_default', configured: false },
    };
    const buildPodOptions = vi.fn(() => {
      state.podOptionsForChelle = schema.podOptionsForChelle;
    });
    const restored = restoreEntryDraft({
      draft: {
        fields: {
          machine: '5',
          kala_id: '999',
          chelle_id: '888',
          ham_chelle: 'تار قبلی',
          ham_pod: 'پود قدیمی',
          metr: '100',
        },
      },
      fields,
      state,
      applyMachine: vi.fn((machine) => {
        state.machine = machine;
      }),
      selectChelle: vi.fn(),
      buildPodOptions,
    });
    expect(restored).toBe(true);
    expect(fields.kalaSelect.value).toBe('');
    expect(fields.chelleSelect.value).toBe('');
    expect(fields.hamChelleInput.value).toBe('');
    expect(fields.podSelect.value).toBe('');
    expect(fields.metrInput.value).toBe('100');
    expect(state.manual).toBe(false);
  });
});
