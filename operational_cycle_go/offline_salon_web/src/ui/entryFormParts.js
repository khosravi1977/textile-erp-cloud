/* Normalizers + markup template for the «ثبت طاقه» form (split out to respect the 800-line file limit). */
import { faKg, normalizeMachineNumber } from './format.js';
import { normalizedFormula, sameText } from './formulaHelper.js';

export function asArray(value) {
  if (Array.isArray(value)) return value;
  if (value && Array.isArray(value.items)) return value.items;
  return [];
}

export function unwrapList(value, key) {
  if (Array.isArray(value)) return value;
  if (value && Array.isArray(value[key])) return value[key];
  return [];
}

export function normalizeLastRoll(value) {
  if (!value || typeof value !== 'object') return null;
  const row = value;
  return {
    roll_code: Number(row.roll_code ?? 0),
    tarikh: String(row.tarikh ?? ''),
    kala_id: Number(row.kala_id ?? 0),
    kala: String(row.kala ?? ''),
    chelle_id: Number(row.chelle_id ?? 0),
    shom_chelle: String(row.shom_chelle ?? ''),
    ham_chelle: String(row.ham_chelle ?? ''),
    ham_pod: String(row.ham_pod ?? ''),
    tar_percent: Number(row.tar_percent),
    pod_percent: Number(row.pod_percent),
  };
}

export function lastRollFormula(lastRoll) {
  if (!lastRoll) return null;
  const tar = Number(lastRoll.tar_percent);
  const pod = Number(lastRoll.pod_percent);
  /* Production only records rolls with both percentages above zero; treat
   * anything else as unusable so the resolved machine default stays in place. */
  if (!Number.isFinite(tar) || !Number.isFinite(pod) || tar <= 0 || pod <= 0) return null;
  return normalizedFormula(tar, pod);
}

/* True when the visible form still represents the exact product/beam/warp/weft
 * tuple recorded by the machine's previous roll, so its percentages are safe
 * to reuse until the user changes one of those fields. */
export function lastRollMatches(lastRoll, selection) {
  if (!lastRoll || !selection) return false;
  const productMatches =
    (lastRoll.kala_id > 0 && Number(selection.productId || 0) === lastRoll.kala_id) ||
    (Boolean(lastRoll.kala) && Boolean(selection.productName) && sameText(lastRoll.kala, selection.productName));
  if (!productMatches) return false;
  const chelleMatches =
    lastRoll.chelle_id > 0
      ? Number(selection.chelleId || 0) === lastRoll.chelle_id
      : Boolean(lastRoll.shom_chelle) && Boolean(selection.shomChelle) && sameText(lastRoll.shom_chelle, selection.shomChelle);
  if (!chelleMatches) return false;
  if (lastRoll.ham_chelle && !sameText(lastRoll.ham_chelle, selection.hamChelle)) return false;
  if (lastRoll.ham_pod && !sameText(lastRoll.ham_pod, selection.hamPod)) return false;
  return true;
}

export function lastRollFormulaIfMatches(lastRoll, selection) {
  return lastRollMatches(lastRoll, selection) ? lastRollFormula(lastRoll) : null;
}

export function lastRollChelleMatches(lastRoll, chelle) {
  if (!lastRoll || !chelle) return false;
  if (lastRoll.chelle_id > 0) return Number(chelle.id) === Number(lastRoll.chelle_id);
  return Boolean(lastRoll.shom_chelle) && sameText(chelle.shom, lastRoll.shom_chelle);
}

export function pickLastRollChelle(list, lastRoll) {
  if (!lastRoll) return null;
  const items = Array.isArray(list) ? list : [];
  if (lastRoll.chelle_id > 0) {
    const byId = items.find((item) => Number(item.id) === Number(lastRoll.chelle_id));
    if (byId) return byId;
  }
  return (lastRoll.shom_chelle && items.find((item) => sameText(item.shom, lastRoll.shom_chelle))) || null;
}

export function pickLastRollProduct(products, lastRoll) {
  if (!lastRoll) return null;
  return (Array.isArray(products) ? products : []).find(
    (item) =>
      item &&
      ((lastRoll.kala_id > 0 && Number(item.id) === Number(lastRoll.kala_id)) ||
        (lastRoll.kala && sameText(item.name, lastRoll.kala)))
  ) || null;
}

export function lastRollKeepPod(lastRoll, chelle, currentPod) {
  if (!lastRoll || !lastRoll.ham_pod || !lastRollChelleMatches(lastRoll, chelle)) return '';
  return sameText(currentPod, lastRoll.ham_pod) ? lastRoll.ham_pod : '';
}

export function normalizeMachineRecord(value) {
  if (typeof value === 'string') return { machine: normalizeMachineNumber(value), recent_chelles: [], active_chelle: null, last_roll: null };
  const record = value || {};
  return {
    machine: normalizeMachineNumber(record.machine ?? record.machin ?? ''),
    recent_chelles: asArray(record.recent_chelles),
    active_chelle: record.active_chelle || null,
    last_roll: normalizeLastRoll(record.last_roll),
  };
}

export function normalizeProduct(value) {
  const row = value || {};
  return { id: Number(row.id ?? row.id_kala_name ?? 0), name: String(row.name ?? row.name_kala_name ?? '') };
}

function finiteNumber(value, fallback = 0) {
  if (value == null || value === '') return fallback;
  const num = Number(value);
  return Number.isFinite(num) ? num : fallback;
}

export function normalizeChelle(value) {
  const row = value || {};
  const warpBalance = finiteNumber(row.warp_balance ?? row.warp);
  const weftBalance = finiteNumber(row.weft_balance ?? row.weft);
  return {
    id: Number(row.chelle_id ?? row.id_chelle ?? 0),
    shom: String(row.shom_chelle ?? ''),
    hambaft: String(row.hambaft ?? row.ham_chelle ?? row.hambaft_chelle ?? ''),
    machine: normalizeMachineNumber(row.machine ?? row.machin_chelle ?? ''),
    weight: finiteNumber(row.weight ?? row.w_chelle),
    warp: warpBalance,
    weft: weftBalance,
    warp_balance: warpBalance,
    weft_balance: weftBalance,
    weft_shortage: finiteNumber(row.weft_shortage),
    podOptions: asArray(row.pod_options ?? row.podOptions),
  };
}

export function normalizePodOption(value) {
  const row = value || {};
  return {
    machine: normalizeMachineNumber(row.machine ?? ''),
    chelle_id: Number(row.chelle_id ?? 0),
    hambaft: String(row.hambaft ?? ''),
    yarn: String(row.yarn ?? ''),
    owner: String(row.owner ?? ''),
    balance: Number(row.balance ?? 0),
    available: row.available == null ? null : Number(row.available),
    selectable: row.recorded === true ? true : row.selectable !== false,
    recorded: row.recorded === true,
  };
}

export function normalizeChelleFormula(value) {
  const row = value || {};
  return {
    chelle_id: Number(row.chelle_id ?? 0),
    machine: normalizeMachineNumber(row.machine ?? ''),
    shom_chelle: String(row.shom_chelle ?? ''),
    kala_name: String(row.kala_name ?? ''),
    ham_chelle: String(row.ham_chelle ?? ''),
    ham_pod: String(row.ham_pod ?? ''),
    tar_percent: Number(row.tar_percent),
    pod_percent: Number(row.pod_percent),
    updated_at: String(row.updated_at ?? ''),
  };
}

export function normalizeMachineFormula(value) {
  const row = value || {};
  return { machine: normalizeMachineNumber(row.machine ?? ''), tar_percent: Number(row.tar_percent), pod_percent: Number(row.pod_percent) };
}

export function podLabel(option) {
  const parts = [option.hambaft];
  if (option.yarn) parts.push(option.yarn);
  if (option.owner) parts.push(option.owner);
  if (option.available != null) parts.push(`مانده ${faKg(option.available)} کیلو`);
  let label = parts.filter(Boolean).join(' - ');
  if (option.selectable === false) label += ' - غیرقابل انتخاب';
  return label;
}

export function chelleLabel(chelle) {
  const parts = [chelle.shom || '—'];
  parts.push(chelle.hambaft || 'بدون همبافت');
  if (chelle.weight) parts.push(`${faKg(chelle.weight)} کیلو`);
  return parts.join(' - ');
}

/* Mirrors the pre-enqueue validation messages; `values` already holds parsed numbers. */
export function validateEntryValues(values, { configured = false, confirmed = false } = {}) {
  const required = [
    [values.machine, 'machine', 'شماره ماشین'],
    [values.kala_id, 'kala_id', 'نام کالا'],
    [values.metr > 0, 'metr', 'متراژ'],
    [values.weight > 0, 'weight', 'وزن'],
    [values.chelle_id, 'chelle_id', 'شماره چله'],
    [values.ham_chelle, 'ham_chelle', 'هم‌بافت تار'],
    [values.ham_pod, 'ham_pod', 'هم‌بافت نخ پود'],
  ];
  const missing = required.filter(([value]) => !value);
  if (missing.length) {
    return { ok: false, fields: missing.map(([, name]) => name), message: `این موارد را کامل کنید: ${missing.map(([, , label]) => label).join('، ')}` };
  }
  const tar = Number(values.tar_percent);
  const pod = Number(values.pod_percent);
  if (!Number.isFinite(tar) || !Number.isFinite(pod) || tar < 0 || tar > 100 || pod < 0 || pod > 100 || Math.abs(tar + pod - 100) > 0.001) {
    return { ok: false, fields: ['tar_percent', 'pod_percent'], message: 'هر درصد باید بین صفر تا صد باشد و جمع تار و پود دقیقاً ۱۰۰ شود' };
  }
  if (tar <= 0 || pod <= 0) {
    return { ok: false, fields: ['tar_percent', 'pod_percent'], message: 'برای ثبت طاقه، درصد مصرف تار و پود هر دو باید بیشتر از صفر باشند' };
  }
  if (!configured && !confirmed) {
    return { ok: false, fields: ['formula_confirmed'], message: 'هم‌بافت یا پارچه جدید است؛ درصد مصرف تار و پود را تأیید کنید' };
  }
  return { ok: true, fields: [] };
}

export function buildEntryPayload(
  values,
  { resubmit = false, manual = false, formulaSource = 'machine_default', configured = false, confirmed = false, tarikh = '' } = {}
) {
  return {
    metr: values.metr,
    weight: values.weight,
    machine: values.machine,
    kala_id: values.kala_id,
    kala: values.kala,
    ham_pod: values.ham_pod,
    ham_chelle: values.ham_chelle,
    shom_chelle: values.shom_chelle,
    chelle_id: values.chelle_id,
    tar_percent: values.tar_percent,
    pod_percent: values.pod_percent,
    formula_confirmed: resubmit ? true : configured ? true : Boolean(confirmed),
    /* A resubmission is always sent as an explicit manual formula so a
     * server-side formula change since the snapshot cannot trigger FORMULA_STALE. */
    formula_source: resubmit || manual ? 'manual' : formulaSource,
    tarikh,
  };
}

export const ENTRY_TEMPLATE = `
  <div class="entry-overview">
  <div class="view-head">
    <h2>ثبت طاقه</h2>
    <p class="view-sub">اطلاعات تولید را ثبت کنید؛ ارسال به سرور پس از اتصال به‌صورت خودکار انجام می‌شود.</p>
  </div>
  <div class="taghe-card" aria-live="polite">
    <span class="taghe-label" data-role="taghe-label">کد طاقه بعدی</span>
    <strong class="taghe-code" data-role="taghe-code">—</strong>
    <small class="taghe-hint" data-role="taghe-hint"></small>
  </div>
  </div>
  <div class="resubmit-banner" data-role="resubmit-banner" role="status" hidden>
    <div>
      <strong>اصلاح طاقه ردشده</strong>
      <span data-role="resubmit-text"></span>
    </div>
    <button type="button" class="btn btn-ghost" data-role="cancel-resubmit">لغو اصلاح</button>
  </div>
  <div class="entry-layout">
    <form class="entry-form" data-role="form" novalidate>
      <fieldset class="form-section">
      <legend><span class="section-number" aria-hidden="true">۱</span>ماشین و مشخصات تولید</legend>
      <div class="form-grid">
        <label class="field">
          <span>شماره ماشین</span>
          <input name="machine" list="offline-salon-machines" inputmode="numeric" autocomplete="off" placeholder="مثلاً ۵" required />
        </label>
        <label class="field">
          <span>نام کالا</span>
          <select name="kala_id" required><option value="">انتخاب کنید</option></select>
        </label>
        <label class="field">
          <span>چله تولید</span>
          <select name="chelle_id" required><option value="">انتخاب کنید</option></select>
          <small class="field-hint">یکی از دو چله آخر ماشین</small>
        </label>
      </div>
      </fieldset>
      <fieldset class="form-section">
      <legend><span class="section-number" aria-hidden="true">۲</span>مقدار تولید و ترکیب نخ</legend>
      <div class="form-grid">
        <label class="field">
          <span>متراژ</span>
          <input name="metr" type="text" inputmode="decimal" dir="ltr" autocomplete="off" spellcheck="false" placeholder="۰٫۰۰" required />
        </label>
        <label class="field">
          <span>وزن (کیلوگرم)</span>
          <input name="weight" type="text" inputmode="decimal" dir="ltr" autocomplete="off" spellcheck="false" placeholder="۰٫۰۰۰" required />
        </label>
        <label class="field">
          <span>هم‌بافت تار / چله</span>
          <input name="ham_chelle" autocomplete="off" required />
        </label>
        <label class="field">
          <span>درصد مصرف تار همین چله</span>
          <input name="tar_percent" type="text" inputmode="decimal" dir="ltr" autocomplete="off" spellcheck="false" required />
          <small class="field-hint">این درصد فقط برای همین چله و همین پارچه ذخیره می‌شود.</small>
        </label>
        <label class="field">
          <span>درصد مصرف پود همین چله</span>
          <input name="pod_percent" type="text" inputmode="decimal" dir="ltr" autocomplete="off" spellcheck="false" required />
          <small class="field-hint">جمع درصد تار و پود باید ۱۰۰ باشد.</small>
        </label>
        <label class="field field-wide">
          <span>هم‌بافت نخ پود</span>
          <select name="ham_pod" required><option value="">انتخاب کنید</option></select>
        </label>
        <label class="field">
          <span>ثبت‌کننده</span>
          <input value="از نشست کاربر واردشده ثبت می‌شود" disabled />
        </label>
      </div>
      </fieldset>
      <datalist id="offline-salon-machines"></datalist>
      <div class="formula-note needs-confirmation" data-role="formula-note">
        <strong data-role="formula-title">هم‌بافت یا پارچه جدید؛ درصدها را تأیید کنید</strong>
        <span>برای ترکیب یکسان هم‌بافت تار، هم‌بافت پود و پارچه دوباره سؤال نمی‌شود. درصد نهایی همراه هر طاقه نگهداری می‌شود.</span>
        <label class="check-line" data-role="formula-confirm-row" hidden>
          <input type="checkbox" name="formula_confirmed" />
          <span>درصد مصرف تار و پود را تأیید می‌کنم</span>
        </label>
      </div>
      <div class="check-row">
        <label class="check-line">
          <input type="checkbox" name="skip_print" />
          <span>بعد از ثبت لیبل چاپ نشود</span>
        </label>
        <span class="date-note">تاریخ ثبت (دستگاه): <b data-role="tarikh"></b></span>
      </div>
      <div class="actions-row">
        <button type="submit" class="btn btn-primary" data-role="submit">ثبت طاقه</button>
        <button type="button" class="btn" data-role="print-draft">چاپ لیبل و بارکد</button>
      </div>
      <div class="error-box" id="entry-error" role="alert" tabindex="-1" data-role="error" hidden></div>
    </form>
    <aside class="entry-side">
      <details class="preview-panel">
      <summary>پیش‌نمایش لیبل</summary>
      <div data-role="preview"></div>
      </details>
      <section class="stock-panel">
        <h3>برآورد موجودی</h3>
        <p class="stock-warning">برآورد آفلاین — کنترل نهایی با سرور</p>
        <dl class="stock-grid">
          <div><dt>مانده تار</dt><dd data-role="stock-warp">—</dd></div>
          <div><dt>مانده پود</dt><dd data-role="stock-weft">—</dd></div>
        </dl>
        <ul class="stock-pods" data-role="stock-pods"></ul>
      </section>
    </aside>
  </div>`;
