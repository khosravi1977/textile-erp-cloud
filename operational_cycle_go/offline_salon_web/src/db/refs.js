/* Reference snapshot tables (ref_*) owned by the DB worker. */

import { sameText } from '../domain/formula.js';

const PERSIAN_DIGITS = '۰۱۲۳۴۵۶۷۸۹';
const ARABIC_DIGITS = '٠١٢٣٤٥٦٧٨٩';

function asciiDigits(value) {
  return String(value == null ? '' : value)
    .replace(/[۰-۹]/g, (ch) => String(PERSIAN_DIGITS.indexOf(ch)))
    .replace(/[٠-٩]/g, (ch) => String(ARABIC_DIGITS.indexOf(ch)));
}

/* Mirrors server canonicalMachineNumber: Persian digits -> ASCII and 7.0 -> 7. */
export function canonicalMachine(value) {
  const raw = asciiDigits(value).trim();
  if (!raw) return '';
  if (/^[+-]?\d+(\.\d+)?$/.test(raw)) {
    const num = Number(raw);
    if (Number.isFinite(num)) return String(num);
  }
  return raw;
}

function parseJson(text, fallback = null) {
  if (text == null || text === '') return fallback;
  try {
    return JSON.parse(text);
  } catch (err) {
    return fallback;
  }
}

function machineMatches(rowMachine, wanted) {
  if (!wanted) return true;
  if (sameText(rowMachine, wanted)) return true;
  const a = canonicalMachine(rowMachine);
  const b = canonicalMachine(wanted);
  return Boolean(a) && a === b;
}

function insertRow(db, sql, bind) {
  db.exec({ sql, bind });
}

/* Replaces every ref_* table in one caller-owned transaction. Never touches
 * outbox, rolls or code_leases. */
export function replaceRefSnapshot(db, snapshot = {}, now = new Date()) {
  const data = snapshot || {};
  const stamp = (now instanceof Date ? now : new Date(now)).toISOString();
  const machines = Array.isArray(data.machines) ? data.machines : [];
  const chelles = Array.isArray(data.chelles) ? data.chelles : [];
  const products = Array.isArray(data.products) ? data.products : [];
  const headers = Array.isArray(data.label_headers) ? data.label_headers : [];
  const formulas = data.formulas || {};
  const chelleFormulas = Array.isArray(formulas.chelle_formulas) ? formulas.chelle_formulas : [];
  const machineFormulas = Array.isArray(formulas.machine_formulas) ? formulas.machine_formulas : [];
  const label = data.label || {};

  db.exec('DELETE FROM ref_machines');
  db.exec('DELETE FROM ref_machine_last_roll');
  db.exec('DELETE FROM ref_chelles');
  db.exec('DELETE FROM ref_pod_options');
  db.exec('DELETE FROM ref_products');
  db.exec('DELETE FROM ref_label_headers');
  db.exec('DELETE FROM ref_chelle_formulas');
  db.exec('DELETE FROM ref_machine_formulas');
  db.exec('DELETE FROM ref_label');

  const counts = { machines: 0, lastRolls: 0, chelles: 0, podOptions: 0, products: 0, labelHeaders: 0, chelleFormulas: 0, machineFormulas: 0, label: 0 };

  for (const item of machines) {
    if (!item || !item.machine) continue;
    insertRow(
      db,
      `INSERT OR REPLACE INTO ref_machines(machine, formula_json, active_chelle_json, recent_chelles_json, updated_at)
       VALUES(?, ?, ?, ?, ?)`,
      [
        String(item.machine),
        JSON.stringify(item.formula || null),
        JSON.stringify(item.active_chelle || null),
        JSON.stringify(Array.isArray(item.recent_chelles) ? item.recent_chelles : []),
        stamp,
      ]
    );
    if (item.last_roll && typeof item.last_roll === 'object') {
      insertRow(
        db,
        'INSERT OR REPLACE INTO ref_machine_last_roll(machine, roll_json, updated_at) VALUES(?, ?, ?)',
        [String(item.machine), JSON.stringify(item.last_roll), stamp]
      );
      counts.lastRolls += 1;
    }
    counts.machines += 1;
  }

  for (const item of chelles) {
    if (!item || item.chelle_id == null) continue;
    const chelleId = Number(item.chelle_id);
    if (!Number.isFinite(chelleId)) continue;
    insertRow(
      db,
      `INSERT OR REPLACE INTO ref_chelles(chelle_id, shom_chelle, hambaft, machine, weight, warp_balance, weft_balance, weft_shortage, updated_at)
       VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
      [
        chelleId,
        item.shom_chelle == null ? '' : String(item.shom_chelle),
        item.hambaft == null ? '' : String(item.hambaft),
        item.machine == null ? '' : String(item.machine),
        Number(item.weight || 0),
        Number(item.warp_balance || 0),
        Number(item.weft_balance || 0),
        Number(item.weft_shortage || 0),
        stamp,
      ]
    );
    counts.chelles += 1;
    const options = Array.isArray(item.pod_options) ? item.pod_options : [];
    for (const option of options) {
      if (!option || !option.hambaft) continue;
      insertRow(
        db,
        `INSERT OR REPLACE INTO ref_pod_options(machine, chelle_id, hambaft, yarn, owner, balance, available, selectable)
         VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
        [
          item.machine == null ? '' : String(item.machine),
          chelleId,
          String(option.hambaft),
          option.yarn == null ? '' : String(option.yarn),
          option.owner == null ? '' : String(option.owner),
          Number(option.balance || 0),
          Number(option.available || 0),
          option.selectable === false || option.selectable === 0 ? 0 : 1,
        ]
      );
      counts.podOptions += 1;
    }
  }

  for (const item of products) {
    if (!item || item.id == null) continue;
    insertRow(db, 'INSERT OR REPLACE INTO ref_products(id, name) VALUES(?, ?)', [Number(item.id), String(item.name || '')]);
    counts.products += 1;
  }

  for (const item of headers) {
    if (!item || item.id == null) continue;
    insertRow(db, 'INSERT OR REPLACE INTO ref_label_headers(id, name) VALUES(?, ?)', [Number(item.id), String(item.name || '')]);
    counts.labelHeaders += 1;
  }

  for (const item of chelleFormulas) {
    if (!item || item.id == null) continue;
    insertRow(
      db,
      `INSERT OR REPLACE INTO ref_chelle_formulas(id, chelle_id, machine, shom_chelle, kala_name, ham_chelle, ham_pod, tar_percent, pod_percent, updated_at)
       VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
      [
        Number(item.id),
        Number(item.chelle_id || 0),
        item.machine == null ? '' : String(item.machine),
        item.shom_chelle == null ? '' : String(item.shom_chelle),
        item.kala_name == null ? '' : String(item.kala_name),
        item.ham_chelle == null ? '' : String(item.ham_chelle),
        item.ham_pod == null ? '' : String(item.ham_pod),
        Number(item.tar_percent || 0),
        Number(item.pod_percent || 0),
        item.updated_at == null ? '' : String(item.updated_at),
      ]
    );
    counts.chelleFormulas += 1;
  }

  for (const item of machineFormulas) {
    if (!item || !item.machine) continue;
    insertRow(
      db,
      'INSERT OR REPLACE INTO ref_machine_formulas(machine, tar_percent, pod_percent) VALUES(?, ?, ?)',
      [String(item.machine), Number(item.tar_percent || 0), Number(item.pod_percent || 0)]
    );
    counts.machineFormulas += 1;
  }

  if (label && (label.header || label.default_header)) {
    insertRow(db, 'INSERT OR REPLACE INTO ref_label(id, header, default_header) VALUES(1, ?, ?)', [
      String(label.header || ''),
      String(label.default_header || label.header || ''),
    ]);
    counts.label = 1;
  }

  return counts;
}

function parseMachineRow(row, lastRoll = null) {
  return {
    machine: String(row.machine),
    formula: parseJson(row.formula_json, null),
    active_chelle: parseJson(row.active_chelle_json, null),
    recent_chelles: parseJson(row.recent_chelles_json, []) || [],
    last_roll: lastRoll && typeof lastRoll === 'object' ? lastRoll : null,
  };
}

/* Everything the entry form needs. With an empty `machine` the complete
 * snapshot (schema, beams, pods, formulas) is returned so selecting a machine
 * can fill the form without another async round-trip. */
export function listRefsForMachine(db, machine = '') {
  const wanted = String(machine == null ? '' : machine).trim();
  const lastRollRows = db.selectObjects('SELECT machine, roll_json FROM ref_machine_last_roll ORDER BY machine');
  const lastRollByMachine = new Map();
  const lastRollByCanonical = new Map();
  for (const row of lastRollRows) {
    const roll = parseJson(row.roll_json, null);
    if (!roll) continue;
    lastRollByMachine.set(String(row.machine), roll);
    lastRollByCanonical.set(canonicalMachine(row.machine), roll);
  }
  const lastRollOf = (machineValue) =>
    lastRollByMachine.get(String(machineValue)) ?? lastRollByCanonical.get(canonicalMachine(machineValue)) ?? null;

  const machineRows = db.selectObjects('SELECT * FROM ref_machines ORDER BY machine');
  const machines = machineRows.map((row) => parseMachineRow(row, lastRollOf(row.machine)));
  const matched = wanted ? machines.find((item) => machineMatches(item.machine, wanted)) || null : null;
  const resolvedMachine = matched ? matched.machine : wanted;

  const chelleRows = resolvedMachine
    ? db.selectObjects('SELECT * FROM ref_chelles WHERE machine = ? ORDER BY chelle_id DESC', [resolvedMachine])
    : db.selectObjects('SELECT * FROM ref_chelles ORDER BY machine, chelle_id DESC');
  const chelles = chelleRows.map((row) => ({ ...row }));
  const chelleIds = chelles.map((row) => Number(row.chelle_id)).filter((id) => Number.isFinite(id));

  let podOptions = [];
  if (resolvedMachine) {
    podOptions = db
      .selectObjects('SELECT * FROM ref_pod_options WHERE machine = ? ORDER BY hambaft', [resolvedMachine])
      .map((row) => ({ ...row, selectable: Number(row.selectable) === 1 }));
  } else {
    podOptions = db
      .selectObjects('SELECT * FROM ref_pod_options ORDER BY machine, chelle_id, hambaft')
      .map((row) => ({ ...row, selectable: Number(row.selectable) === 1 }));
  }

  let chelleFormulas = [];
  if (!resolvedMachine) {
    chelleFormulas = db.selectObjects('SELECT * FROM ref_chelle_formulas ORDER BY id');
  } else if (chelleIds.length) {
    const marks = chelleIds.map(() => '?').join(',');
    chelleFormulas = db.selectObjects(
      `SELECT * FROM ref_chelle_formulas WHERE machine = ? OR chelle_id IN (${marks}) ORDER BY id`,
      [resolvedMachine, ...chelleIds]
    );
  } else {
    chelleFormulas = db.selectObjects('SELECT * FROM ref_chelle_formulas WHERE machine = ? ORDER BY id', [resolvedMachine]);
  }

  const machineFormulas = db.selectObjects('SELECT * FROM ref_machine_formulas ORDER BY machine');
  const products = db.selectObjects('SELECT * FROM ref_products ORDER BY name');
  const labelRow = db.selectObject('SELECT header, default_header FROM ref_label WHERE id = 1');
  const label = labelRow ? { header: labelRow.header, default_header: labelRow.default_header } : null;

  return {
    machine: matched,
    machines,
    chelles,
    podOptions,
    chelleFormulas,
    machineFormulas,
    label,
    products,
  };
}

export function listLabelHeaders(db) {
  return db.selectObjects('SELECT * FROM ref_label_headers ORDER BY name');
}

export default {
  canonicalMachine,
  replaceRefSnapshot,
  listRefsForMachine,
  listLabelHeaders,
};
