/* Dependency-free XLSX reader (ZIP + raw DEFLATE + SpreadsheetML XML) used by
 * the «ورود از اکسل» tab. Runs fully in the browser so it also works offline
 * inside the installed PWA (no CDN, no external library).
 *
 * Workbook layout expected by the salon sheet:
 *   A = کد طاقه, B = متراژ, C = شماره ماشین, D = وزن (کیلوگرم)
 */

const FA_DIGITS = '۰۱۲۳۴۵۶۷۸۹';
const AR_DIGITS = '٠١٢٣٤٥٦٧٨٩';

/* --------------------------------------------------------------- numbers */

export function faToEn(value) {
  return String(value == null ? '' : value)
    .replace(/[۰-۹]/g, (ch) => String(FA_DIGITS.indexOf(ch)))
    .replace(/[٠-٩]/g, (ch) => String(AR_DIGITS.indexOf(ch)));
}

export function toFa(value) {
  return faToEn(value).replace(/\d/g, (d) => FA_DIGITS.charAt(Number(d)));
}

/** Unique plain decimal string suitable for writing into the form inputs. */
export function fmtNumber(value) {
  if (typeof value !== 'number' || !Number.isFinite(value)) return '';
  const rounded = Math.round(value * 1e6) / 1e6;
  return String(rounded);
}

/** Formatting for the on-screen table and cards (Persian digits, «٫» decimal). */
export function faNum(value) {
  const text = fmtNumber(value);
  if (!text) return '—';
  return toFa(text).replace(/\./g, '٫');
}

/**
 * Parse one spreadsheet cell to a number.
 * Supports Persian/Arabic digits, «٫» and «/» decimal separators (e.g. ۲۰/۹)
 * and thousands separators. Returns null for empty / non-numeric text.
 */
export function parseNumber(value) {
  if (value == null) return null;
  let text = faToEn(value).trim();
  if (!text) return null;
  text = text.replace(/[٬,\u060C\s\u200c\u200e\u200f]/g, '').replace(/[٫/]/g, '.');
  if (!/^[+-]?(?:\d+(?:\.\d*)?|\.\d+)$/.test(text)) return null;
  const num = Number(text);
  return Number.isFinite(num) ? num : null;
}

/* ----------------------------------------------------- raw DEFLATE (ZIP) */

const LEN_BASE = [3, 4, 5, 6, 7, 8, 9, 10, 11, 13, 15, 17, 19, 23, 27, 31, 35, 43, 51, 59, 67, 83, 99, 115, 131, 163, 195, 227, 258];
const LEN_EXTRA = [0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5, 0];
const DIST_BASE = [1, 2, 3, 4, 5, 7, 9, 13, 17, 25, 33, 49, 65, 97, 129, 193, 257, 385, 513, 769, 1025, 1537, 2049, 3073, 4097, 6145, 8193, 12289, 16385, 24577];
const DIST_EXTRA = [0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 9, 9, 10, 10, 11, 11, 12, 12, 13, 13];
const CL_ORDER = [16, 17, 18, 0, 8, 7, 9, 6, 10, 5, 11, 4, 12, 3, 13, 2, 14, 1, 15];

/** Inflate a RAW DEFLATE stream (RFC 1951) without external dependencies. */
export function inflateRaw(src) {
  let pos = 0;
  let bitBuf = 0;
  let bitCnt = 0;
  let out = new Uint8Array(Math.max(1024, src.length * 3));
  let outLen = 0;

  function ensure(extra) {
    if (outLen + extra <= out.length) return;
    let cap = out.length * 2;
    while (cap < outLen + extra) cap *= 2;
    const next = new Uint8Array(cap);
    next.set(out.subarray(0, outLen));
    out = next;
  }
  function readBit() {
    if (bitCnt === 0) {
      if (pos >= src.length) throw new Error('فایل فشرده ناقص است');
      bitBuf = src[pos++];
      bitCnt = 8;
    }
    const bit = bitBuf & 1;
    bitBuf >>= 1;
    bitCnt -= 1;
    return bit;
  }
  function readBits(n) {
    let value = 0;
    for (let i = 0; i < n; i += 1) value |= readBit() << i;
    return value;
  }
  function buildHuffman(lengths, n) {
    const MAX_BITS = 15;
    const counts = new Int32Array(MAX_BITS + 1);
    for (let i = 0; i < n; i += 1) {
      const len = lengths[i];
      if (len > MAX_BITS) throw new Error('کد هافمن نامعتبر است');
      counts[len] += 1;
    }
    counts[0] = 0;
    let left = 1;
    for (let len = 1; len <= MAX_BITS; len += 1) {
      left <<= 1;
      left -= counts[len];
      if (left < 0) throw new Error('کد هافمن نامعتبر است');
    }
    const offs = new Int32Array(MAX_BITS + 2);
    for (let len = 1; len <= MAX_BITS; len += 1) offs[len + 1] = offs[len] + counts[len];
    const symbols = new Int32Array(n);
    const work = new Int32Array(offs);
    for (let sym = 0; sym < n; sym += 1) {
      const len = lengths[sym];
      if (len) symbols[work[len]++] = sym;
    }
    return { counts, symbols };
  }
  function decode(huffman) {
    let code = 0;
    let first = 0;
    let index = 0;
    for (let len = 1; len <= 15; len += 1) {
      code |= readBit();
      const count = huffman.counts[len];
      if (code - count < first) return huffman.symbols[index + (code - first)];
      index += count;
      first += count;
      first <<= 1;
      code <<= 1;
    }
    throw new Error('کد هافمن نامعتبر است');
  }

  let fixedLit = null;
  let fixedDist = null;
  let finalBlock = 0;
  do {
    finalBlock = readBit();
    const type = readBits(2);

    if (type === 0) {
      /* Uncompressed stored block. */
      bitBuf = 0;
      bitCnt = 0;
      if (pos + 4 > src.length) throw new Error('بلوک ذخیره‌شده ناقص است');
      const len = src[pos] | (src[pos + 1] << 8);
      const nlen = src[pos + 2] | (src[pos + 3] << 8);
      pos += 4;
      if (((len ^ 0xffff) & 0xffff) !== nlen) throw new Error('بلوک ذخیره‌شده نامعتبر است');
      if (pos + len > src.length) throw new Error('بلوک ذخیره‌شده ناقص است');
      ensure(len);
      out.set(src.subarray(pos, pos + len), outLen);
      outLen += len;
      pos += len;
      continue;
    }

    let lit;
    let dist;
    if (type === 1) {
      if (!fixedLit) {
        const fl = new Uint8Array(288);
        let k;
        for (k = 0; k < 144; k += 1) fl[k] = 8;
        for (; k < 256; k += 1) fl[k] = 9;
        for (; k < 280; k += 1) fl[k] = 7;
        for (; k < 288; k += 1) fl[k] = 8;
        const fd = new Uint8Array(32);
        for (k = 0; k < 32; k += 1) fd[k] = 5;
        fixedLit = buildHuffman(fl, 288);
        fixedDist = buildHuffman(fd, 32);
      }
      lit = fixedLit;
      dist = fixedDist;
    } else if (type === 2) {
      const hlit = readBits(5) + 257;
      const hdist = readBits(5) + 1;
      const hclen = readBits(4) + 4;
      if (hlit > 286 || hdist > 30) throw new Error('جدول کد فشرده‌سازی نامعتبر است');
      const clLens = new Uint8Array(19);
      for (let ci = 0; ci < hclen; ci += 1) clLens[CL_ORDER[ci]] = readBits(3);
      const clH = buildHuffman(clLens, 19);
      const lens = new Uint8Array(hlit + hdist);
      let idx = 0;
      while (idx < lens.length) {
        const sym = decode(clH);
        if (sym < 16) {
          lens[idx++] = sym;
          continue;
        }
        let repeat;
        let fill = 0;
        if (sym === 16) {
          if (idx === 0) throw new Error('جدول کد فشرده‌سازی نامعتبر است');
          fill = lens[idx - 1];
          repeat = 3 + readBits(2);
        } else if (sym === 17) {
          repeat = 3 + readBits(3);
        } else {
          repeat = 11 + readBits(7);
        }
        if (idx + repeat > lens.length) throw new Error('جدول کد فشرده‌سازی نامعتبر است');
        while (repeat--) lens[idx++] = fill;
      }
      lit = buildHuffman(lens.subarray(0, hlit), hlit);
      dist = buildHuffman(lens.subarray(hlit), hdist);
    } else {
      throw new Error('نوع بلوک فشرده‌سازی نامعتبر است');
    }

    for (;;) {
      const sym = decode(lit);
      if (sym < 256) {
        ensure(1);
        out[outLen++] = sym;
      } else if (sym === 256) {
        break;
      } else {
        const li = sym - 257;
        if (li >= 29) throw new Error('طول تکرار نامعتبر است');
        const length = LEN_BASE[li] + readBits(LEN_EXTRA[li]);
        const di = decode(dist);
        if (di >= 30) throw new Error('فاصله تکرار نامعتبر است');
        const distance = DIST_BASE[di] + readBits(DIST_EXTRA[di]);
        if (distance > outLen) throw new Error('فاصله تکرار نامعتبر است');
        ensure(length);
        for (let ri = 0; ri < length; ri += 1) {
          out[outLen] = out[outLen - distance];
          outLen += 1;
        }
      }
    }
  } while (!finalBlock);

  return out.subarray(0, outLen);
}

function decodeUtf8(bytes) {
  return new TextDecoder('utf-8').decode(bytes);
}

/** Read the ZIP central directory and expose entries by path. */
export function readZip(u8) {
  const dv = new DataView(u8.buffer, u8.byteOffset, u8.byteLength);
  let eocd = -1;
  const min = Math.max(0, u8.length - 65557);
  for (let i = u8.length - 22; i >= min; i -= 1) {
    if (u8[i] === 0x50 && u8[i + 1] === 0x4b && u8[i + 2] === 0x05 && u8[i + 3] === 0x06) {
      eocd = i;
      break;
    }
  }
  if (eocd < 0) throw new Error('فایل انتخاب‌شده یک فایل xlsx معتبر نیست');
  const total = dv.getUint16(eocd + 10, true);
  let off = dv.getUint32(eocd + 16, true);
  const entries = new Map();
  const names = [];
  for (let n = 0; n < total; n += 1) {
    if (off + 46 > u8.length || dv.getUint32(off, true) !== 0x02014b50) throw new Error('ساختار فایل xlsx معتبر نیست');
    const method = dv.getUint16(off + 10, true);
    const compSize = dv.getUint32(off + 20, true);
    const nameLen = dv.getUint16(off + 28, true);
    const extraLen = dv.getUint16(off + 30, true);
    const cmtLen = dv.getUint16(off + 32, true);
    const lho = dv.getUint32(off + 42, true);
    const name = decodeUtf8(u8.subarray(off + 46, off + 46 + nameLen)).replace(/\\/g, '/').replace(/^\/+/, '');
    entries.set(name, { method, compSize, lho });
    names.push(name);
    off += 46 + nameLen + extraLen + cmtLen;
  }
  return {
    names,
    has: (name) => entries.has(name),
    read(name) {
      const entry = entries.get(name);
      if (!entry) return null;
      if (entry.lho + 30 > u8.length || dv.getUint32(entry.lho, true) !== 0x04034b50) throw new Error('ساختار فایل xlsx معتبر نیست');
      const nl = dv.getUint16(entry.lho + 26, true);
      const el = dv.getUint16(entry.lho + 28, true);
      const start = entry.lho + 30 + nl + el;
      if (start + entry.compSize > u8.length) throw new Error('ساختار فایل xlsx معتبر نیست');
      const data = u8.subarray(start, start + entry.compSize);
      if (entry.method === 0) return data;
      if (entry.method === 8) return inflateRaw(data);
      throw new Error('روش فشرده‌سازی داخل فایل پشتیبانی نمی‌شود');
    },
  };
}

/* ------------------------------------------------------------- XML bits */

function decodeXml(value) {
  return String(value == null ? '' : value).replace(/&(#x[0-9a-fA-F]+|#\d+|amp|lt|gt|quot|apos);/g, (match, group) => {
    if (group === 'amp') return '&';
    if (group === 'lt') return '<';
    if (group === 'gt') return '>';
    if (group === 'quot') return '"';
    if (group === 'apos') return "'";
    if (group.charAt(0) === '#') {
      const code = group.charAt(1) === 'x' || group.charAt(1) === 'X' ? parseInt(group.slice(2), 16) : parseInt(group.slice(1), 10);
      return Number.isFinite(code) ? String.fromCodePoint(code) : match;
    }
    return match;
  });
}

function parseAttrs(source) {
  const attrs = {};
  const re = /([A-Za-z_][\w:.-]*)\s*=\s*(?:"([^"]*)"|'([^']*)')/g;
  let match;
  const text = String(source == null ? '' : source);
  while ((match = re.exec(text))) attrs[match[1]] = match[2] != null ? match[2] : match[3];
  return attrs;
}

/** Concatenate text runs of a string item, ignoring phonetic (<rPh>) runs. */
function textRuns(xml) {
  const cleaned = String(xml).replace(/<rPh\b[\s\S]*?<\/rPh>/g, '');
  let out = '';
  const re = /<t\b[^>]*>([\s\S]*?)<\/t>/g;
  let match;
  while ((match = re.exec(cleaned))) out += decodeXml(match[1]);
  return out;
}

function colIndexFromRef(ref) {
  const match = /^([A-Z]+)/.exec(String(ref || ''));
  if (!match) return -1;
  let n = 0;
  for (let i = 0; i < match[1].length; i += 1) n = n * 26 + (match[1].charCodeAt(i) - 64);
  return n - 1;
}

function resolveZipPath(baseDir, target) {
  const raw = String(target || '').replace(/\\/g, '/');
  if (raw.charAt(0) === '/') return raw.replace(/^\/+/, '');
  const parts = `${baseDir}/${raw}`.split('/');
  const out = [];
  for (const part of parts) {
    if (part === '' || part === '.') continue;
    if (part === '..') out.pop();
    else out.push(part);
  }
  return out.join('/');
}

/* ------------------------------------------------------------- workbook */

/**
 * Parse the first worksheet of an xlsx file.
 * Returns { sheetName, rows: [{ excelRow, code, metr, machine, weight, raw, issues, duplicate? }], skipped }.
 * Non-numeric / non-positive column A rows are skipped and counted in `skipped`.
 */
export function parseWorkbook(u8) {
  const zip = readZip(u8);
  const wbBytes = zip.read('xl/workbook.xml');
  if (!wbBytes) throw new Error('ساختار فایل xlsx معتبر نیست (workbook پیدا نشد)');
  const wbText = decodeUtf8(wbBytes);

  let sheetName = '';
  let rid = '';
  const sheetMatch = /<sheet\b([^>]*?)\/?>/.exec(wbText);
  if (sheetMatch) {
    const attrs = parseAttrs(sheetMatch[1]);
    sheetName = attrs.name || '';
    rid = attrs['r:id'] || attrs.id || '';
  }

  let sheetPath = '';
  const relsBytes = zip.read('xl/_rels/workbook.xml.rels');
  if (relsBytes && rid) {
    const relsText = decodeUtf8(relsBytes);
    const relRe = /<Relationship\b([^>]*?)\/?>/g;
    let relMatch;
    while ((relMatch = relRe.exec(relsText))) {
      const attrs = parseAttrs(relMatch[1]);
      if (attrs.Id === rid && attrs.Target) {
        sheetPath = resolveZipPath('xl', attrs.Target);
        break;
      }
    }
  }
  if (!sheetPath || !zip.has(sheetPath)) {
    const candidates = zip.names
      .filter((name) => /^xl\/worksheets\/sheet\d+\.xml$/i.test(name))
      .sort((a, b) => a.length - b.length || (a < b ? -1 : a > b ? 1 : 0));
    if (candidates.length) sheetPath = candidates[0];
  }
  const sheetBytes = sheetPath ? zip.read(sheetPath) : null;
  if (!sheetBytes) throw new Error('شیت اطلاعات در فایل اکسل پیدا نشد');
  const sheetText = decodeUtf8(sheetBytes);

  const shared = [];
  const sstBytes = zip.read('xl/sharedStrings.xml');
  if (sstBytes) {
    const sstText = decodeUtf8(sstBytes);
    const siRe = /<si\b[^>]*>([\s\S]*?)<\/si>/g;
    let siMatch;
    while ((siMatch = siRe.exec(sstText))) shared.push(textRuns(siMatch[1]));
  }

  const rows = [];
  let skipped = 0;
  const rowRe = /<row\b([^>]*?)(?:\/>|>([\s\S]*?)<\/row>)/g;
  let rowMatch;
  let lastRowNum = 0;
  while ((rowMatch = rowRe.exec(sheetText))) {
    const rowAttrs = parseAttrs(rowMatch[1]);
    let rowNum = Number(rowAttrs.r);
    if (!Number.isFinite(rowNum) || rowNum <= 0) rowNum = lastRowNum + 1;
    lastRowNum = rowNum;
    const body = rowMatch[2] || '';
    const cells = [];
    let seq = 0;

    const cellRe = /<c\b([^>]*?)(?:\/>|>([\s\S]*?)<\/c>)/g;
    let cellMatch;
    while ((cellMatch = cellRe.exec(body))) {
      const cellAttrs = parseAttrs(cellMatch[1]);
      let col = cellAttrs.r ? colIndexFromRef(cellAttrs.r) : seq;
      if (col < 0) col = seq;
      seq = col + 1;
      if (col > 3) continue;
      const type = cellAttrs.t || 'n';
      const inner = cellMatch[2] || '';
      let val = '';
      if (type === 'inlineStr') {
        val = textRuns(inner);
      } else {
        const valueMatch = /<v\b[^>]*>([\s\S]*?)<\/v>/.exec(inner);
        const rawValue = valueMatch ? decodeXml(valueMatch[1]) : '';
        if (type === 's') {
          const si = Number(rawValue);
          val = Number.isFinite(si) && si >= 0 && si < shared.length ? shared[si] : '';
        } else if (type === 'b') {
          val = rawValue === '1' ? 'TRUE' : 'FALSE';
        } else if (type === 'e') {
          val = '';
        } else {
          val = rawValue;
        }
      }
      cells[col] = val;
    }

    if (!cells.length) continue;
    const rawA = String(cells[0] == null ? '' : cells[0]).trim();
    const rawB = String(cells[1] == null ? '' : cells[1]).trim();
    const rawC = String(cells[2] == null ? '' : cells[2]).trim();
    const rawD = String(cells[3] == null ? '' : cells[3]).trim();
    if (!rawA && !rawB && !rawC && !rawD) continue;

    const code = parseNumber(rawA);
    if (code == null || !Number.isFinite(code) || Math.floor(code) !== code || code <= 0) {
      skipped += 1;
      continue;
    }

    const metr = parseNumber(rawB);
    const machine = parseNumber(rawC);
    const weight = parseNumber(rawD);
    const issues = {};
    if (metr == null || metr <= 0) issues.metr = 'متراژ نامعتبر';
    if (machine == null || machine < 0 || Math.floor(machine) !== machine) issues.machine = 'شماره ماشین نامعتبر';
    if (weight == null || weight <= 0) issues.weight = 'وزن نامعتبر';
    else if (weight > 1000) issues.weightLarge = true;

    rows.push({
      excelRow: rowNum,
      code,
      metr,
      machine,
      weight,
      raw: { metr: rawB, machine: rawC, weight: rawD },
      issues,
    });
  }

  /* Duplicate codes: the first occurrence wins, later ones are marked. */
  const seen = new Set();
  for (const row of rows) {
    if (seen.has(row.code)) row.duplicate = true;
    else seen.add(row.code);
  }

  return { sheetName, rows, skipped };
}
