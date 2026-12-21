import { describe, expect, it } from 'vitest';
import { applySchema, SCHEMA_STATEMENTS } from '../src/db/schema.js';
import { listRefsForMachine, replaceRefSnapshot } from '../src/db/refs.js';

/* Node 22.13+ ships node:sqlite. Resolve through process.getBuiltinModule so
 * Vite does not try to bundle the builtin like a package. */
const { DatabaseSync } = process.getBuiltinModule('node:sqlite');

/* The production worker uses sqlite-wasm; node:sqlite exposes the same SQL
 * dialect so the reference store can be exercised against a real database. */
function openDatabase() {
  const raw = new DatabaseSync(':memory:');
  for (const statement of SCHEMA_STATEMENTS) raw.exec(statement);
  return {
    raw,
    db: {
      exec(arg) {
        if (typeof arg === 'string') {
          raw.exec(arg);
          return;
        }
        raw.prepare(arg.sql).run(...(arg.bind || []));
      },
      selectObjects(sql, params = []) {
        return raw.prepare(sql).all(...params).map((row) => ({ ...row }));
      },
      selectObject(sql, params = []) {
        const row = raw.prepare(sql).get(...params);
        return row ? { ...row } : undefined;
      },
    },
  };
}

function sampleSnapshot() {
  return {
    machines: [
      {
        machine: '5',
        formula: { tar_percent: 65, pod_percent: 35 },
        active_chelle: { chelle_id: 21, shom_chelle: '201', hambaft: 'تار جدید', machine: '5', weight: 300 },
        recent_chelles: [{ chelle_id: 21, shom_chelle: '201', hambaft: 'تار جدید', weight: 300 }],
        last_roll: {
          roll_code: 102, tarikh: '1405/09/27', kala_id: 12, kala: 'پارچه',
          chelle_id: 20, shom_chelle: '200', ham_chelle: 'تار قبلی', ham_pod: 'پود قبلی',
          tar_percent: 65, pod_percent: 35,
        },
      },
      {
        machine: '8',
        formula: { tar_percent: 50, pod_percent: 50 },
        active_chelle: { chelle_id: 31, shom_chelle: '301', hambaft: 'تار هشتم', machine: '8', weight: 250 },
        recent_chelles: [],
        last_roll: null,
      },
    ],
    chelles: [
      {
        chelle_id: 20, shom_chelle: '200', hambaft: 'تار قبلی', machine: '5', weight: 310,
        warp_balance: 250, weft_balance: 120, weft_shortage: 0,
        pod_options: [{ hambaft: 'پود قبلی', yarn: 'پلی‌استر', owner: 'انبار', balance: 120, available: 90, selectable: true }],
      },
      {
        chelle_id: 21, shom_chelle: '201', hambaft: 'تار جدید', machine: '5', weight: 300,
        warp_balance: 300, weft_balance: 80, weft_shortage: 0,
        pod_options: [{ hambaft: 'پود جدید', yarn: 'نخ', owner: 'انبار', balance: 80, available: 80, selectable: true }],
      },
      {
        chelle_id: 31, shom_chelle: '301', hambaft: 'تار هشتم', machine: '8', weight: 250,
        warp_balance: 200, weft_balance: 60, weft_shortage: 0, pod_options: [],
      },
    ],
    products: [{ id: 12, name: 'پارچه' }],
    label_headers: [{ id: 1, name: 'بافندگی پرگل' }],
    formulas: {
      chelle_formulas: [{
        id: 7, chelle_id: 20, machine: '5', shom_chelle: '200', kala_name: 'پارچه',
        ham_chelle: 'تار قبلی', ham_pod: 'پود قبلی', tar_percent: 65, pod_percent: 35, updated_at: '2026-12-18',
      }],
      machine_formulas: [{ machine: '5', tar_percent: 65, pod_percent: 35 }],
    },
    label: { header: 'بافندگی پرگل', default_header: 'بافندگی پرگل' },
  };
}

describe('offline reference store', () => {
  it('migrates the old beam key without losing queued work, then stores separate weft per machine', () => {
    const { raw, db } = openDatabase();
    raw.exec(`DROP TABLE ref_chelles;
      CREATE TABLE ref_chelles(chelle_id INTEGER PRIMARY KEY, shom_chelle TEXT, hambaft TEXT, machine TEXT,
        weight REAL, warp_balance REAL, weft_balance REAL, weft_shortage REAL, updated_at TEXT NOT NULL);
      INSERT INTO ref_chelles VALUES(9,'3713','warp','13',432.9,6.13,143.55,0,'before');
      INSERT INTO outbox(client_uuid,payload_json,payload_hash,created_at,updated_at) VALUES('keep-me','{}','hash','before','before');
      INSERT INTO code_leases(lease_id,device_id,start_code,end_code,next_code) VALUES('lease','device',372,396,392)`);
    applySchema(db);
    applySchema(db);
    expect(listRefsForMachine(db, '13').chelles[0]).toMatchObject({ chelle_id: 9, warp_balance: 6.13, weft_balance: 143.55 });
    const chelles = ['13', '15'].map((machine, index) => ({
      machine, chelle_id: 9, shom_chelle: '3713', warp_balance: 6.13, weft_balance: index ? 3 : 143.55,
      pod_options: [{ hambaft: '85160', available: index ? 3 : 143.55 }],
    }));
    replaceRefSnapshot(db, { machines: [{ machine: '13' }, { machine: '15' }], chelles });
    expect(listRefsForMachine(db).chelles).toHaveLength(2);
    for (const [machine, expected] of [['۱۳', 143.55], ['15', 3]]) {
      const refs = listRefsForMachine(db, machine);
      expect(refs.chelles).toHaveLength(1);
      expect(refs.chelles[0]).toMatchObject({ warp_balance: 6.13, weft_balance: expected });
      expect(refs.podOptions[0].available).toBe(expected);
    }
    expect(db.selectObject('SELECT client_uuid,status FROM outbox')).toEqual({ client_uuid: 'keep-me', status: 'pending' });
    expect(db.selectObject('SELECT next_code FROM code_leases').next_code).toBe(392);
    raw.close();
  });

  it('returns the whole snapshot when no machine is selected', () => {
    const { db } = openDatabase();
    const counts = replaceRefSnapshot(db, sampleSnapshot());
    expect(counts.lastRolls).toBe(1);

    const refs = listRefsForMachine(db, '');
    expect(refs.chelles.map((item) => item.chelle_id)).toEqual([21, 20, 31]);
    expect(refs.podOptions.map((item) => item.hambaft)).toEqual(['پود قبلی', 'پود جدید']);
    expect(refs.chelleFormulas).toHaveLength(1);
    expect(refs.machineFormulas).toHaveLength(1);
    expect(refs.products).toHaveLength(1);

    const machine5 = refs.machines.find((item) => item.machine === '5');
    const machine8 = refs.machines.find((item) => item.machine === '8');
    expect(machine5.last_roll).toMatchObject({
      roll_code: 102, kala_id: 12, kala: 'پارچه', chelle_id: 20, shom_chelle: '200',
      ham_chelle: 'تار قبلی', ham_pod: 'پود قبلی', tar_percent: 65, pod_percent: 35,
    });
    expect(machine8.last_roll).toBeNull();
  });

  it('attaches the last roll when filtering by a canonical machine number', () => {
    const { db } = openDatabase();
    replaceRefSnapshot(db, sampleSnapshot());

    const refs = listRefsForMachine(db, '5.0');
    expect(refs.machine.machine).toBe('5');
    expect(refs.machine.last_roll.roll_code).toBe(102);
    expect(refs.chelles.every((item) => item.machine === '5')).toBe(true);
    expect(refs.podOptions.every((item) => item.machine === '5')).toBe(true);
    expect(refs.machines).toHaveLength(2);
  });

  it('clears previous last rolls when a newer snapshot no longer has one', () => {
    const { db } = openDatabase();
    replaceRefSnapshot(db, sampleSnapshot());
    const next = sampleSnapshot();
    next.machines[0].last_roll = null;
    const counts = replaceRefSnapshot(db, next);
    expect(counts.lastRolls).toBe(0);
    const refs = listRefsForMachine(db, '5');
    expect(refs.machine.last_roll).toBeNull();
  });
});
