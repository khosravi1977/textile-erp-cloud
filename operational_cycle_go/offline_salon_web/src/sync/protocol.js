/* Wire protocol helpers shared by the DB worker (hash at enqueue) and the sync
 * engine (batch envelope). Pure JS, no browser APIs required except crypto
 * (with a deterministic fallback), so it is fully unit-testable in Node. */

const encoder = new TextEncoder();

/* ---------------------------------------------------------------- canonical */

function canonicalValue(value) {
  if (value === null || value === undefined) return null;
  const type = typeof value;
  if (type === 'number') return Number.isFinite(value) ? value : null;
  if (type === 'string' || type === 'boolean') return value;
  if (Array.isArray(value)) return value.map((item) => canonicalValue(item));
  if (type === 'object') {
    if (typeof value.toJSON === 'function') return canonicalValue(value.toJSON());
    const out = {};
    for (const key of Object.keys(value).sort()) {
      if (value[key] === undefined) continue;
      out[key] = canonicalValue(value[key]);
    }
    return out;
  }
  return null;
}

/* Recursively sorted keys + JSON.stringify number formatting. Stable across
 * object key order, which is what the server hashes. */
export function canonicalJson(value) {
  return JSON.stringify(canonicalValue(value));
}

/* -------------------------------------------------------------------- sha256 */

const SHA256_K = new Uint32Array([
  0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
  0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
  0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
  0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
  0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
  0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
  0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
  0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
]);

function rotr(value, bits) {
  return (value >>> bits) | (value << (32 - bits));
}

export function sha256HexFallback(text) {
  const bytes = encoder.encode(String(text));
  const bitLength = bytes.length * 8;
  const paddedLength = Math.ceil((bytes.length + 9) / 64) * 64;
  const padded = new Uint8Array(paddedLength);
  padded.set(bytes);
  padded[bytes.length] = 0x80;
  const view = new DataView(padded.buffer);
  view.setUint32(paddedLength - 8, Math.floor(bitLength / 0x100000000));
  view.setUint32(paddedLength - 4, bitLength >>> 0);

  const hash = new Uint32Array([
    0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19,
  ]);
  const w = new Uint32Array(64);

  for (let offset = 0; offset < paddedLength; offset += 64) {
    for (let i = 0; i < 16; i += 1) w[i] = view.getUint32(offset + i * 4);
    for (let i = 16; i < 64; i += 1) {
      const s0 = rotr(w[i - 15], 7) ^ rotr(w[i - 15], 18) ^ (w[i - 15] >>> 3);
      const s1 = rotr(w[i - 2], 17) ^ rotr(w[i - 2], 19) ^ (w[i - 2] >>> 10);
      w[i] = (w[i - 16] + s0 + w[i - 7] + s1) >>> 0;
    }
    let a = hash[0];
    let b = hash[1];
    let c = hash[2];
    let d = hash[3];
    let e = hash[4];
    let f = hash[5];
    let g = hash[6];
    let h = hash[7];
    for (let i = 0; i < 64; i += 1) {
      const s1 = rotr(e, 6) ^ rotr(e, 11) ^ rotr(e, 25);
      const ch = (e & f) ^ (~e & g);
      const t1 = (h + s1 + ch + SHA256_K[i] + w[i]) >>> 0;
      const s0 = rotr(a, 2) ^ rotr(a, 13) ^ rotr(a, 22);
      const maj = (a & b) ^ (a & c) ^ (b & c);
      const t2 = (s0 + maj) >>> 0;
      h = g;
      g = f;
      f = e;
      e = (d + t1) >>> 0;
      d = c;
      c = b;
      b = a;
      a = (t1 + t2) >>> 0;
    }
    hash[0] = (hash[0] + a) >>> 0;
    hash[1] = (hash[1] + b) >>> 0;
    hash[2] = (hash[2] + c) >>> 0;
    hash[3] = (hash[3] + d) >>> 0;
    hash[4] = (hash[4] + e) >>> 0;
    hash[5] = (hash[5] + f) >>> 0;
    hash[6] = (hash[6] + g) >>> 0;
    hash[7] = (hash[7] + h) >>> 0;
  }

  let hex = '';
  for (const word of hash) hex += word.toString(16).padStart(8, '0');
  return hex;
}

function toHex(bytes) {
  let hex = '';
  for (const byte of bytes) hex += byte.toString(16).padStart(2, '0');
  return hex;
}

export async function sha256Hex(text) {
  const input = String(text);
  const subtle = globalThis.crypto && globalThis.crypto.subtle;
  if (subtle && typeof subtle.digest === 'function') {
    try {
      const digest = await subtle.digest('SHA-256', encoder.encode(input));
      return toHex(new Uint8Array(digest));
    } catch (err) {
      /* fall through to the pure JS implementation */
    }
  }
  return sha256HexFallback(input);
}

export async function payloadHashOf(payload) {
  return sha256Hex(canonicalJson(payload));
}

/* --------------------------------------------------------------------- uuid */

export function randomUuid() {
  const cryptoObj = globalThis.crypto;
  if (cryptoObj && typeof cryptoObj.randomUUID === 'function') {
    try {
      return cryptoObj.randomUUID();
    } catch (err) {
      /* fall through */
    }
  }
  const bytes = new Uint8Array(16);
  if (cryptoObj && typeof cryptoObj.getRandomValues === 'function') {
    cryptoObj.getRandomValues(bytes);
  } else {
    for (let i = 0; i < 16; i += 1) bytes[i] = Math.floor(Math.random() * 256);
  }
  bytes[6] = (bytes[6] & 0x0f) | 0x40;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  const hex = toHex(bytes);
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

/* ------------------------------------------------------------------- jalali */

export const JALALI_DATE_RE = /^\d{4}\/\d{2}\/\d{2}$/;

const JALALI_BREAKS = [
  -61, 9, 38, 199, 426, 686, 756, 818, 1111, 1181, 1210, 1635, 2060, 2097, 2192, 2262, 2324, 2394,
  2456, 3178,
];

function div(a, b) {
  return ~~(a / b);
}

function mod(a, b) {
  return a - ~~(a / b) * b;
}

function jalCal(jy) {
  const gy = jy + 621;
  let leapJ = -14;
  let jp = JALALI_BREAKS[0];
  let jump = 0;
  for (let i = 1; i < JALALI_BREAKS.length; i += 1) {
    const jm = JALALI_BREAKS[i];
    jump = jm - jp;
    if (jy < jm) break;
    leapJ += div(jump, 33) * 8 + div(mod(jump, 33), 4);
    jp = jm;
  }
  let n = jy - jp;
  leapJ += div(n, 33) * 8 + div(mod(n, 33) + 3, 4);
  if (mod(jump, 33) === 4 && jump - n === 4) leapJ += 1;
  const leapG = div(gy, 4) - div((div(gy, 100) + 1) * 3, 4) - 150;
  const march = 20 + leapJ - leapG;
  if (jump - n < 6) n = n - jump + div(jump + 4, 33) * 33;
  let leap = mod(mod(n + 1, 33) - 1, 4);
  if (leap === -1) leap = 4;
  return { leap, gy, march };
}

function g2d(gy, gm, gd) {
  let day = div((gy + div(gm - 8, 6) + 100100) * 1461, 4) + div(153 * mod(gm + 9, 12) + 2, 5) + gd - 34840408;
  day = day - div(div(gy + 100100 + div(gm - 8, 6), 100) * 3, 4) + 752;
  return day;
}

function d2g(jdn) {
  let j = 4 * jdn + 139361631;
  j += div(div(4 * jdn + 183187720, 146097) * 3, 4) * 4 - 3908;
  const i = div(mod(j, 1461), 4) * 5 + 308;
  const gd = div(mod(i, 153), 5) + 1;
  const gm = mod(div(i, 153), 12) + 1;
  const gy = div(j, 1461) - 100100 + div(8 - gm, 6);
  return { gy, gm, gd };
}

function d2j(jdn) {
  const gy = d2g(jdn).gy;
  let jy = gy - 621;
  const r = jalCal(jy);
  const jdn1f = g2d(gy, 3, r.march);
  let k = jdn - jdn1f;
  if (k >= 0) {
    if (k <= 185) {
      return { jy, jm: 1 + div(k, 31), jd: mod(k, 31) + 1 };
    }
    k -= 186;
  } else {
    jy -= 1;
    k += 179;
    if (r.leap === 1) k += 1;
  }
  return { jy, jm: 7 + div(k, 30), jd: mod(k, 30) + 1 };
}

function pad2(value) {
  return String(value).padStart(2, '0');
}

/* Device-local Jalali date as `YYYY/MM/DD` (the format the server accepts). */
export function jalaliToday(date = new Date()) {
  const source = date instanceof Date ? date : new Date(date);
  const valid = Number.isFinite(source.getTime()) ? source : new Date();
  const j = d2j(g2d(valid.getFullYear(), valid.getMonth() + 1, valid.getDate()));
  return `${j.jy}/${pad2(j.jm)}/${pad2(j.jd)}`;
}

export function isValidJalaliDate(value) {
  return JALALI_DATE_RE.test(String(value == null ? '' : value));
}

/* ------------------------------------------------------------------ payload */

function text(value) {
  return value == null ? '' : String(value).trim();
}

function number(value, fallback = 0) {
  const num = Number(value);
  return Number.isFinite(num) ? num : fallback;
}

function integer(value, fallback = 0) {
  const num = Number(value);
  return Number.isFinite(num) ? Math.trunc(num) : fallback;
}

/* Exactly the payload fields accepted by the server `production_roll` handler. */
export function buildRollPayload(draft = {}) {
  const tarikh = isValidJalaliDate(draft.tarikh) ? text(draft.tarikh) : jalaliToday();
  return {
    metr: number(draft.metr),
    weight: number(draft.weight),
    machine: text(draft.machine),
    kala_id: integer(draft.kala_id ?? draft.kalaId),
    kala: text(draft.kala ?? draft.kalaName),
    ham_pod: text(draft.ham_pod ?? draft.hamPod),
    ham_chelle: text(draft.ham_chelle ?? draft.hamChelle),
    shom_chelle: text(draft.shom_chelle ?? draft.shomChelle),
    chelle_id: integer(draft.chelle_id ?? draft.chelleId),
    tar_percent: number(draft.tar_percent ?? draft.tarPercent),
    pod_percent: number(draft.pod_percent ?? draft.podPercent),
    formula_confirmed: Boolean(draft.formula_confirmed ?? draft.formulaConfirmed),
    formula_source: text(draft.formula_source ?? draft.formulaSource) || 'machine_default',
    tarikh,
  };
}

/* One outbox row -> one `records[]` entry. `client_seq` is the local outbox id
 * so the server can see per-device capture order. */
export function buildSyncRecord(row = {}) {
  let payload = row.payload;
  if (payload == null && typeof row.payload_json === 'string') {
    try {
      payload = JSON.parse(row.payload_json);
    } catch (err) {
      payload = {};
    }
  }
  if (payload == null) payload = {};
  return {
    client_uuid: String(row.client_uuid || row.clientUuid || ''),
    entity_type: String(row.entity_type || row.entityType || 'production_roll'),
    client_seq: integer(row.id ?? row.client_seq ?? row.clientSeq, 0),
    captured_at: String(row.captured_at || row.capturedAt || row.created_at || row.createdAt || ''),
    lease_id: String(row.lease_id || row.leaseId || ''),
    roll_code: integer(row.roll_code ?? row.rollCode, 0),
    payload_hash: String(row.payload_hash || row.payloadHash || ''),
    payload,
  };
}

export function buildSyncBatch({ deviceId, appVersion, batchId, rows, records } = {}) {
  const source = Array.isArray(records) ? records : Array.isArray(rows) ? rows.map(buildSyncRecord) : [];
  return {
    device_id: String(deviceId || ''),
    app_version: String(appVersion || ''),
    batch_id: String(batchId || randomUuid()),
    records: source,
  };
}

export default {
  canonicalJson,
  sha256Hex,
  sha256HexFallback,
  payloadHashOf,
  randomUuid,
  jalaliToday,
  isValidJalaliDate,
  JALALI_DATE_RE,
  buildRollPayload,
  buildSyncRecord,
  buildSyncBatch,
};
