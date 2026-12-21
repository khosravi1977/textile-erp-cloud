/* «ثبت طاقه» form - mirrors the main Salon form semantics (App.jsx Salon component). */
import { resolveFormula, formulaSourceText, sameText } from './formulaHelper.js';
import { createLabelPreview, DEFAULT_LABEL_HEADER } from './labelPreview.js';
import { printLabel } from './labelPrint.js';
import { estimateStock } from './stockEstimate.js';
import { faKg, jalaliDisplay, jalaliTodayString, normalizeMachineNumber, parseDecimalNumber } from './format.js';
import { resubmitBannerText } from '../domain/rejections.js';
import { draftFieldsFromForm, readEntryDraft, writeEntryDraft, clearEntryDraft, restoreEntryDraft } from './entryDraft.js';
import { bindEntryEvents } from './entryFormEvents.js';
import { applyExcelRowToEntry } from './entryExcel.js';
import { bulkSubmitExcelRowsToEntry } from './entryBulkExcel.js';
import { renderMachineList, renderProducts, renderChelleOptions, renderPodOptions } from './entryOptions.js';
import { createMachineRefsRefresher } from './machineRefsRefresh.js';
import { normalizeLeaseDemandCount, requestCodeLeaseForDemand } from './codeLeaseDemand.js';
import {
  asArray,
  unwrapList,
  normalizeMachineRecord,
  normalizeProduct,
  normalizeChelle,
  normalizePodOption,
  normalizeChelleFormula,
  normalizeMachineFormula,
  lastRollFormulaIfMatches,
  lastRollChelleMatches,
  lastRollKeepPod,
  pickLastRollChelle,
  pickLastRollProduct,
  validateEntryValues,
  buildEntryPayload,
  ENTRY_TEMPLATE,
} from './entryFormParts.js';

const LEASE_EXHAUSTED_MESSAGE = 'بازه کد طاقه تمام شده است؛ برای دریافت کد جدید به اینترنت وصل شوید.';

export function createEntryForm(ctx) {
  const { services, toast } = ctx;
  const { db } = services;

  const element = document.createElement('section');
  element.className = 'view entry-view';
  element.innerHTML = ENTRY_TEMPLATE;

  const $ = (role) => element.querySelector(`[data-role="${role}"]`);
  const form = $('form');
  const machineInput = form.elements.machine;
  const kalaSelect = form.elements.kala_id;
  const metrInput = form.elements.metr;
  const weightInput = form.elements.weight;
  const tarInput = form.elements.tar_percent;
  const podInput = form.elements.pod_percent;
  const podSelect = form.elements.ham_pod;
  const chelleSelect = form.elements.chelle_id;
  const hamChelleInput = form.elements.ham_chelle;
  const skipPrintInput = form.elements.skip_print;
  const formulaConfirmInput = form.elements.formula_confirmed;
  const formulaConfirmRow = $('formula-confirm-row');
  const formulaNote = $('formula-note');
  const formulaTitle = $('formula-title');
  const tagheLabel = $('taghe-label');
  const tagheCode = $('taghe-code');
  const tagheHint = $('taghe-hint');
  const leaseDemand = document.createElement('div');
  leaseDemand.className = 'lease-demand';
  leaseDemand.innerHTML = `<label>تعداد کد موردنیاز
    <input data-role="lease-count" type="text" maxlength="3" pattern="[0-9۰-۹٠-٩]*" value="1" inputmode="numeric">
  </label><button type="button" class="btn" data-role="lease-request">درخواست کد آفلاین</button>
  <small>حداکثر ۱۰۰ کد در هر درخواست.</small>`;
  const leaseHost = element.querySelector('.taghe-card') || form;
  leaseHost.appendChild(leaseDemand);
  const leaseCountInput = leaseDemand.querySelector('[data-role="lease-count"]');
  const leaseRequestButton = leaseDemand.querySelector('[data-role="lease-request"]');
  const resubmitBanner = $('resubmit-banner');
  const resubmitText = $('resubmit-text');
  const errorBox = $('error');
  const submitButton = $('submit');
  const printDraftButton = $('print-draft');
  const machineList = element.querySelector('#offline-salon-machines');
  const stockWarp = $('stock-warp');
  const stockWeft = $('stock-weft');
  const stockPods = $('stock-pods');
  const tarikhNote = $('tarikh');
  const preview = createLabelPreview();
  $('preview').appendChild(preview.element);

  const state = {
    machines: [],
    products: [],
    labelHeader: DEFAULT_LABEL_HEADER,
    machine: '',
    machineChelles: [],
    chelles: [],
    podOptions: [],
    podOptionsForChelle: [],
    chelleFormulas: [],
    machineFormulas: [],
    chelle: null,
    chelleId: 0,
    shom: '',
    lastRoll: null,
    formula: { tar_percent: 50, pod_percent: 50, source: 'machine_default', configured: false },
    manual: false,
    lease: null,
    rolls: [],
    snapshotLoadedAt: '',
    resubmit: null,
    draftRestored: false,
    autoFillDirty: false,
    busy: false,
  };

  const draftStorage = (() => {
    try {
      return window.localStorage;
    } catch (err) {
      return null;
    }
  })();

  function draftFieldRefs() {
    return { machineInput, kalaSelect, chelleSelect, metrInput, weightInput, hamChelleInput, podSelect, tarInput, podInput };
  }

  /* Reload references after a machine-triggered server refresh. When the
   * operator has not edited any auto-filled field since entering the machine,
   * re-apply the machine so the latest previous roll / weft hambaft is shown;
   * otherwise keep the manual edits and only rebuild the option lists. */
  async function applyRefreshedRefs() {
    if (state.resubmit || !state.machine) return;
    const machine = state.machine;
    const ok = await refresh();
    if (ok && !state.autoFillDirty && state.machine === machine) {
      applyMachine(machine);
      persistDraft();
    }
  }

  const refsRefresher = createMachineRefsRefresher({
    sync: services.sync,
    isOnline: () => typeof navigator === 'undefined' || navigator.onLine !== false,
    onRefreshed: applyRefreshedRefs,
  });

  function persistDraft() {
    if (state.resubmit || state.busy) return;
    writeEntryDraft(draftFieldsFromForm(draftFieldRefs()), draftStorage);
  }

  function restoreSavedDraft() {
    if (state.resubmit) return;
    const draft = readEntryDraft(draftStorage);
    if (!draft) return;
    const restored = restoreEntryDraft({
      draft,
      fields: draftFieldRefs(),
      state,
      applyMachine,
      selectChelle,
      buildPodOptions,
      updateFormulaNote,
      updatePreview,
      updateStock,
      updateTagheCard,
    });
    if (!restored) return;
    state.autoFillDirty = true;
    toast('پیش‌نویس ثبت‌نشده فرم بازیابی شد؛ اطلاعات را بازبینی و ثبت کنید.', 'info', 6000);
  }

  tarikhNote.textContent = jalaliDisplay(jalaliTodayString());
  try {
    skipPrintInput.checked = window.localStorage.getItem('offline-salon-skip-print') === '1';
  } catch (err) {
    skipPrintInput.checked = false;
  }

  function previewCode() {
    if (state.resubmit) return state.resubmit.rollCode || '';
    if (state.lease && Number(state.lease.next_code) <= Number(state.lease.end_code)) return state.lease.next_code;
    return '';
  }

  function updateTagheCard() {
    if (state.resubmit) {
      tagheLabel.textContent = 'کد طاقه (حفظ‌شده)';
      tagheCode.textContent = state.resubmit.rollCode || '—';
      tagheHint.textContent = 'این کد رزروشده است؛ اصلاح همین طاقه با همین کد ارسال می‌شود.';
      return;
    }
    if (state.lease && Number(state.lease.next_code) > Number(state.lease.end_code)) {
      tagheLabel.textContent = 'کد طاقه بعدی';
      tagheCode.textContent = '—';
      tagheHint.textContent = LEASE_EXHAUSTED_MESSAGE;
      return;
    }
    if (previewCode()) {
      const lease = state.lease;
      const remaining = Number(lease.end_code) - Number(lease.next_code) + 1;
      tagheLabel.textContent = 'کد طاقه بعدی';
      tagheCode.textContent = String(lease.next_code);
      tagheHint.textContent = `بازه رزروشده ${lease.start_code} تا ${lease.end_code} — باقی‌مانده ${faKg(remaining)} کد`;
      return;
    }
    tagheLabel.textContent = 'کد طاقه بعدی';
    tagheCode.textContent = '—';
    tagheHint.textContent = 'در انتظار اتصال برای دریافت کد';
  }

  function isConfigured() {
    return Boolean(state.resubmit) || state.manual || state.formula.configured;
  }

  function updateFormulaNote() {
    const source = state.resubmit ? 'manual' : state.manual ? 'manual' : state.formula.source;
    formulaTitle.textContent = formulaSourceText(source);
    formulaNote.classList.toggle('configured', isConfigured());
    formulaNote.classList.toggle('needs-confirmation', !isConfigured());
    formulaConfirmRow.hidden = isConfigured();
    if (isConfigured()) formulaConfirmInput.checked = false;
    submitButton.textContent = state.resubmit
      ? 'ثبت اصلاح و ارسال مجدد'
      : isConfigured()
        ? 'ثبت طاقه'
        : 'تأیید درصد و ثبت طاقه';
  }

  function updatePreview() {
    preview.update(
      {
        id: previewCode(),
        metr: metrInput.value,
        weight: weightInput.value,
        hamChelle: hamChelleInput.value,
        hamPod: podSelect.value,
        shomChelle: state.shom,
      },
      state.labelHeader
    );
  }

  function updateStock() {
    const estimate = estimateStock({
      chelle: state.chelle,
      podOptions: state.podOptionsForChelle,
      rolls: state.rolls,
      snapshotLoadedAt: state.snapshotLoadedAt,
    });
    stockWarp.textContent = estimate.warpRemaining == null ? '—' : `${faKg(estimate.warpRemaining)} کیلو`;
    stockWeft.textContent = estimate.weftRemaining == null ? '—' : `${faKg(estimate.weftRemaining)} کیلو`;
    stockPods.textContent = '';
    if (!estimate.pod.length) {
      const item = document.createElement('li');
      item.className = 'stock-empty';
      item.textContent = 'هم‌بافت پودی برای این چله در اطلاعات مرجع ثبت نشده است.';
      stockPods.appendChild(item);
      return;
    }
    for (const option of estimate.pod) {
      const item = document.createElement('li');
      item.textContent = `${option.hambaft}: ${faKg(option.available)} کیلو`;
      stockPods.appendChild(item);
    }
  }

  function markInvalidFields(names) {
    const invalid = Array.isArray(names) ? names : [];
    const pairs = [['machine', machineInput], ['kala_id', kalaSelect], ['chelle_id', chelleSelect], ['metr', metrInput], ['weight', weightInput], ['ham_chelle', hamChelleInput], ['ham_pod', podSelect], ['tar_percent', tarInput], ['pod_percent', podInput]];
    for (const [name, input] of pairs) {
      if (typeof input.setAttribute !== 'function') continue;
      if (invalid.includes(name)) {
        input.setAttribute('aria-invalid', 'true');
        input.setAttribute('aria-describedby', 'entry-error');
      } else {
        input.removeAttribute('aria-invalid');
        input.removeAttribute('aria-describedby');
      }
    }
  }

  function showError(message, { focus = false } = {}) {
    errorBox.textContent = String(message || '');
    errorBox.hidden = !message;
    if (!message || !focus) return;
    if (typeof errorBox.focus === 'function') errorBox.focus();
    if (typeof errorBox.scrollIntoView === 'function') errorBox.scrollIntoView({ block: 'nearest' });
  }

  function clearError() {
    errorBox.textContent = '';
    errorBox.hidden = true;
    markInvalidFields([]);
  }

  function updateResubmitBanner() {
    resubmitBanner.hidden = !state.resubmit;
    if (!state.resubmit) return;
    resubmitText.textContent = resubmitBannerText(state.resubmit);
  }

  /* -------------------------------------------------------------- data io */

  /* Always load the full snapshot: the operator may pick any machine next and
   * switching must not depend on an extra DB round-trip while offline. */
  async function loadRefs() {
    const refs = (await db.listRefsForMachine('')) || {};
    state.machines = asArray(refs.machines).map(normalizeMachineRecord);
    state.products = asArray(refs.products).map(normalizeProduct);
    const label = refs.label || {};
    state.labelHeader = typeof label.header === 'string' && label.header ? label.header : DEFAULT_LABEL_HEADER;
    state.chelles = asArray(refs.chelles).map(normalizeChelle);
    state.podOptions = asArray(refs.podOptions).map(normalizePodOption);
    state.chelleFormulas = (asArray(refs.chelleFormulas).length ? asArray(refs.chelleFormulas) : unwrapList(refs.formulas && refs.formulas.chelle_formulas)).map(normalizeChelleFormula);
    state.machineFormulas = (asArray(refs.machineFormulas).length ? asArray(refs.machineFormulas) : unwrapList(refs.formulas && refs.formulas.machine_formulas)).map(normalizeMachineFormula);
    if (!state.podOptions.length) {
      for (const chelle of state.chelles) {
        for (const option of chelle.podOptions) {
          state.podOptions.push(normalizePodOption({ ...option, machine: chelle.machine, chelle_id: chelle.id }));
        }
      }
    }
  }

  /* Prefer the full refs.chelles record (it carries warp/weft balances and pod
   * options) over the lighter recent_chelles / active_chelle entries. */
  function preferFullChelle(chelle) {
    if (!chelle) return null;
    if (chelle.id > 0) {
      const full = state.chelles.find((item) => item.id === chelle.id && sameText(item.machine, state.machine));
      if (full) return full;
    }
    return chelle;
  }

  function lastRollFor(machine) {
    const record = state.machines.find((item) => sameText(item.machine, machine));
    return record && record.last_roll ? record.last_roll : null;
  }

  function pushUniqueChelle(list, rawChelle) {
    if (!rawChelle || (rawChelle.machine && !sameText(rawChelle.machine, state.machine))) return;
    const chelle = preferFullChelle(rawChelle);
    if (chelle.id > 0) {
      const index = list.findIndex((item) => item.id === chelle.id);
      if (index >= 0) return;
    } else if (list.some((item) => sameText(item.shom, chelle.shom) && sameText(item.hambaft, chelle.hambaft))) {
      return;
    }
    list.push(chelle);
  }

  function buildMachineChelles(machine, extra) {
    const list = [];
    const record = state.machines.find((item) => sameText(item.machine, machine));
    if (record) {
      if (record.active_chelle) pushUniqueChelle(list, normalizeChelle(record.active_chelle));
      for (const chelle of asArray(record.recent_chelles).map(normalizeChelle)) pushUniqueChelle(list, chelle);
    }
    if (extra) pushUniqueChelle(list, extra);
    for (const chelle of state.chelles.filter((item) => sameText(item.machine, machine))) pushUniqueChelle(list, chelle);
    if (record && record.last_roll) {
      const lastRoll = record.last_roll;
      let prior = pickLastRollChelle(list, lastRoll);
      if (!prior) {
        const derived = normalizeChelle({
          chelle_id: lastRoll.chelle_id, shom_chelle: lastRoll.shom_chelle, hambaft: lastRoll.ham_chelle, machine,
        });
        if (derived.id > 0 || derived.shom) {
          list.unshift(derived);
          prior = derived;
        }
      } else if (list[0] !== prior) {
        list.splice(list.indexOf(prior), 1);
        list.unshift(prior);
      }
    }
    state.machineChelles = list;
    renderChelleOptions(chelleSelect, list, state.chelleId);
    return list;
  }

  function buildPodOptions(machine, chelleId, extraHambaft) {
    let list = state.podOptions.filter((option) => sameText(option.machine, machine) && Number(option.chelle_id) === Number(chelleId));
    if (!list.length && state.chelle && state.chelle.podOptions.length) {
      list = state.chelle.podOptions.map((option) => normalizePodOption({ ...option, machine, chelle_id: chelleId }));
    }
    if (extraHambaft && (state.resubmit || !list.some((option) => sameText(option.hambaft, extraHambaft)))) {
      /* A rejected roll's saved ham_pod must always stay selectable, even when
       * the snapshot marks that weft option as exhausted / non-selectable. */
      if (list.some((option) => sameText(option.hambaft, extraHambaft))) {
        list = list.map((option) =>
          sameText(option.hambaft, extraHambaft) ? { ...option, selectable: true, recorded: true } : option
        );
      } else {
        list = [{ machine, chelle_id: Number(chelleId), hambaft: extraHambaft, yarn: '', owner: '', balance: 0, available: null, selectable: true, recorded: true }, ...list];
      }
    }
    state.podOptionsForChelle = list;
    renderPodOptions(podSelect, list);
    return list;
  }

  function applyFormula() {
    const product = state.products.find((item) => String(item.id) === String(kalaSelect.value));
    const resolved = resolveFormula({
      chelleId: state.chelleId,
      machine: state.machine,
      kalaName: product ? product.name : '',
      hamChelle: hamChelleInput.value,
      hamPod: podSelect.value,
      chelleFormulas: state.chelleFormulas,
      machineFormulas: state.machineFormulas,
    });
    state.formula = resolved;
    if (!state.manual && !state.resubmit) {
      const fallback = resolved.configured ? null : lastRollFormulaIfMatches(state.lastRoll, {
        productId: product ? product.id : 0, productName: product ? product.name : '',
        chelleId: state.chelleId, shomChelle: state.shom,
        hamChelle: hamChelleInput.value, hamPod: podSelect.value,
      });
      if (fallback) state.formula = { ...resolved, ...fallback };
      tarInput.value = String(fallback ? fallback.tar_percent : resolved.tar_percent);
      podInput.value = String(fallback ? fallback.pod_percent : resolved.pod_percent);
    }
    updateFormulaNote();
    updatePreview();
  }

  function selectChelle(chelle, defaults = null) {
    state.chelle = chelle || null;
    state.chelleId = chelle ? chelle.id : 0;
    state.shom = chelle ? chelle.shom : '';
    chelleSelect.value = chelle ? String(chelle.id) : '';
    if (chelle) {
      hamChelleInput.value = (defaults && defaults.ham_chelle) || chelle.hambaft || '';
      hamChelleInput.readOnly = false;
    }
    state.manual = false;
    const priorPod = defaults && defaults.ham_pod ? defaults.ham_pod : '';
    buildPodOptions(state.machine, state.chelleId, priorPod);
    if (priorPod) {
      const option = state.podOptionsForChelle.find((item) => sameText(item.hambaft, priorPod) && item.selectable !== false);
      if (option) podSelect.value = option.hambaft;
    }
    applyFormula();
    updateStock();
  }

  function applyMachine(machine) {
    const canonical = normalizeMachineNumber(machine);
    state.machine = canonical;
    machineInput.value = canonical;
    state.manual = false;
    state.autoFillDirty = false;
    if (!canonical) {
      state.lastRoll = null;
      state.machineChelles = [];
      state.podOptionsForChelle = [];
      renderChelleOptions(chelleSelect, [], 0);
      renderPodOptions(podSelect, []);
      state.chelle = null;
      state.chelleId = 0;
      state.shom = '';
      hamChelleInput.value = '';
      updatePreview();
      updateStock();
      updateFormulaNote();
      return;
    }
    const lastRoll = lastRollFor(canonical);
    state.lastRoll = lastRoll;
    const list = buildMachineChelles(canonical, null);
    const activeId = Number(state.machines.find((item) => sameText(item.machine, canonical))?.active_chelle?.chelle_id);
    const active = list.find((item) => item.id === activeId && item.warp_balance > 0 && item.weft_balance > 0 &&
      state.podOptions.some((option) => sameText(option.machine, canonical) && option.chelle_id === activeId &&
        option.selectable !== false && option.available > 0));
    const preferred = active || pickLastRollChelle(list, lastRoll) || list[0] || null;
    const product = pickLastRollProduct(state.products, lastRoll);
    if (lastRoll) kalaSelect.value = product ? String(product.id) : '';
    selectChelle(preferred, lastRollChelleMatches(lastRoll, preferred) ? lastRoll : null);
    updateTagheCard();
  }

  async function refresh() {
    try {
      state.snapshotLoadedAt = (await db.getMeta('snapshot_loaded_at')) || '';
      state.lease = await db.getActiveLease('production_roll');
      state.rolls = asArray(await db.listRolls('all'));
      await loadRefs();
      state.lastRoll = state.machine ? lastRollFor(state.machine) : null;
      renderMachineList(machineList, state.machines);
      renderProducts(kalaSelect, state.products);
      if (state.machine && !state.resubmit) {
        const previousChelleId = state.chelleId;
        const editedWarp = hamChelleInput.value !== (state.chelle ? state.chelle.hambaft : '');
        const chelles = buildMachineChelles(state.machine, null);
        state.chelle = chelles.find((item) => item.id === previousChelleId) || chelles[0] || null;
        state.chelleId = state.chelle ? state.chelle.id : 0;
        state.shom = state.chelle ? state.chelle.shom : '';
        chelleSelect.value = state.chelleId ? String(state.chelleId) : '';
        if (!editedWarp || state.chelleId !== previousChelleId) {
          hamChelleInput.value = state.chelle ? state.chelle.hambaft : '';
        }
        if (state.chelleId !== previousChelleId) state.manual = false;
        buildPodOptions(state.machine, state.chelleId, lastRollKeepPod(state.lastRoll, state.chelle, podSelect.value));
        applyFormula();
      }
      updateTagheCard();
      updatePreview();
      updateStock();
      updateFormulaNote();
      if (!state.draftRestored) {
        state.draftRestored = true;
        restoreSavedDraft();
      }
      return true;
    } catch (err) {
      showError(err && err.message ? err.message : 'اطلاعات مرجع خوانده نشد؛ ابتدا آنلاین شوید.');
      return false;
    }
  }

  leaseRequestButton.addEventListener('click', async () => {
    let count;
    try {
      count = normalizeLeaseDemandCount(leaseCountInput.value);
    } catch (err) {
      toast(err.message, 'error');
      leaseCountInput.focus();
      return;
    }
    if (navigator.onLine === false) {
      toast('برای دریافت کد به اینترنت وصل شوید؛ درخواست رزرو ثبت نشد.', 'error');
      return;
    }
    if (typeof services.requestCodeLease !== 'function') {
      toast('درخواست کد در دسترس نیست.', 'error');
      return;
    }
    leaseRequestButton.disabled = true;
    try {
      const lease = await requestCodeLeaseForDemand({ db, requestCodeLease: services.requestCodeLease, count });
      state.lease = await db.getActiveLease('production_roll');
      updateTagheCard();
      if (ctx.refreshShell) ctx.refreshShell();
      toast(`بازه ${lease.start_code} تا ${lease.end_code} در دسترس این دستگاه است.`, 'success');
    } catch (err) {
      toast((err && err.message) || 'دریافت بازه کد انجام نشد؛ می‌توانید همین درخواست را دوباره بفرستید.', 'error');
    } finally {
      leaseRequestButton.disabled = false;
    }
  });

  /* --------------------------------------------------------------- actions */

  function readForm() {
    const product = state.products.find((item) => String(item.id) === String(kalaSelect.value));
    return {
      machine: normalizeMachineNumber(machineInput.value),
      kala_id: Number(kalaSelect.value || 0),
      kala: product ? product.name : '',
      metr: parseDecimalNumber(metrInput.value),
      weight: parseDecimalNumber(weightInput.value),
      tar_percent: parseDecimalNumber(tarInput.value),
      pod_percent: parseDecimalNumber(podInput.value),
      ham_pod: String(podSelect.value || '').trim(),
      ham_chelle: String(hamChelleInput.value || '').trim(),
      shom_chelle: state.shom,
      chelle_id: Number(state.chelleId || 0),
      skip_print: Boolean(skipPrintInput.checked),
    };
  }

  function resetForm() {
    machineInput.value = '';
    kalaSelect.value = '';
    metrInput.value = '';
    weightInput.value = '';
    tarInput.value = '50';
    podInput.value = '50';
    hamChelleInput.value = '';
    podSelect.textContent = '';
    chelleSelect.textContent = '';
    formulaConfirmInput.checked = false;
    clearError();
    clearEntryDraft(draftStorage);
    state.machine = '';
    state.chelle = null;
    state.chelleId = 0;
    state.shom = '';
    state.lastRoll = null;
    state.manual = false;
    state.autoFillDirty = false;
    state.machineChelles = [];
    state.podOptionsForChelle = [];
    state.formula = { tar_percent: 50, pod_percent: 50, source: 'machine_default', configured: false };
    renderChelleOptions(chelleSelect, [], 0);
    renderPodOptions(podSelect, []);
    updateTagheCard();
    updatePreview();
    updateStock();
    updateFormulaNote();
  }

  async function onSubmit(event) {
    event.preventDefault();
    if (state.busy) return;
    clearError();
    const values = readForm();
    const confirmed = Boolean(formulaConfirmInput.checked);
    const validation = validateEntryValues(values, { configured: isConfigured(), confirmed });
    if (!validation.ok) {
      markInvalidFields(validation.fields);
      showError(validation.message, { focus: true });
      toast(validation.message, 'error');
      return;
    }
    markInvalidFields([]);
    const payload = buildEntryPayload(values, {
      resubmit: Boolean(state.resubmit),
      manual: state.manual,
      formulaSource: state.formula.source,
      configured: isConfigured(),
      confirmed,
      tarikh: jalaliTodayString(),
    });
    const wasResubmit = Boolean(state.resubmit);
    const printData = {
      id: previewCode(),
      metr: values.metr,
      weight: values.weight,
      hamChelle: values.ham_chelle,
      hamPod: values.ham_pod,
      shomChelle: values.shom_chelle,
    };
    state.busy = true;
    submitButton.disabled = true;
    const originalText = submitButton.textContent;
    submitButton.textContent = 'در حال ثبت...';
    try {
      const result = wasResubmit
        ? await db.resubmitRejected(state.resubmit.clientUuid, payload)
        : await db.allocateCodeAndEnqueue(payload);
      if (!result || result.ok === false) {
        if (result && result.code === 'LEASE_EXHAUSTED') {
          showError(LEASE_EXHAUSTED_MESSAGE, { focus: true });
          toast(LEASE_EXHAUSTED_MESSAGE, 'error', 8000);
          await refresh();
          if (navigator.onLine !== false) ctx.requestSync && ctx.requestSync('lease');
          return;
        }
        const message = (result && (result.message || result.error)) || 'ثبت طاقه انجام نشد؛ دوباره تلاش کنید.';
        showError(message, { focus: true });
        toast(message, 'error');
        return;
      }
      const rollCode = result.roll_code != null ? result.roll_code : printData.id;
      printData.id = rollCode || printData.id;
      toast(wasResubmit ? 'اصلاح طاقه ثبت شد و در صف ارسال قرار گرفت' : 'طاقه ثبت شد (در صف ارسال)', 'success', 5000);
      if (!values.skip_print && printData.id) printLabel(printData, state.labelHeader);
      state.resubmit = null;
      updateResubmitBanner();
      resetForm();
      await refresh();
      if (ctx.refreshShell) ctx.refreshShell();
      if (navigator.onLine !== false) ctx.requestSync && ctx.requestSync('enqueue');
    } catch (err) {
      if (err && err.code === 'LEASE_EXHAUSTED') {
        showError(LEASE_EXHAUSTED_MESSAGE, { focus: true });
        toast(LEASE_EXHAUSTED_MESSAGE, 'error', 8000);
        await refresh();
        if (navigator.onLine !== false) ctx.requestSync && ctx.requestSync('lease');
        return;
      }
      const message = (err && err.message) || 'ثبت طاقه انجام نشد؛ دوباره تلاش کنید.';
      showError(message, { focus: true });
      toast(message, 'error');
    } finally {
      state.busy = false;
      submitButton.disabled = false;
      submitButton.textContent = originalText;
      updateFormulaNote();
    }
  }

  function printCurrent() {
    const code = previewCode();
    if (!code) {
      toast('کد طاقه مشخص نیست؛ برای دریافت کد جدید به اینترنت وصل شوید.', 'error');
      return;
    }
    printLabel(
      {
        id: code,
        metr: metrInput.value,
        weight: weightInput.value,
        hamChelle: hamChelleInput.value,
        hamPod: podSelect.value,
        shomChelle: state.shom,
      },
      state.labelHeader
    );
  }

  async function startResubmit(item) {
    clearError();
    state.resubmit = {
      clientUuid: item.client_uuid,
      rollCode: Number(item.roll_code || 0),
      errorCode: String(item.error_code ?? item.errorCode ?? ''),
      errorMessage: String(item.error_message ?? item.errorMessage ?? ''),
    };
    state.manual = true;
    const machine = normalizeMachineNumber(item.machine || '');
    try {
      await loadRefs();
    } catch (err) {
      /* keep previously loaded refs */
    }
    renderMachineList(machineList, state.machines);
    renderProducts(kalaSelect, state.products);
    state.machine = machine;
    machineInput.value = machine;
    const savedChelle = item.chelle_id
      ? normalizeChelle({ chelle_id: item.chelle_id, shom_chelle: item.shom_chelle, hambaft: item.ham_chelle, machine })
      : null;
    const chelleList = buildMachineChelles(machine, savedChelle);
    const chosenChelle = savedChelle
      ? chelleList.find((entry) => (savedChelle.id > 0 ? entry.id === savedChelle.id : sameText(entry.shom, savedChelle.shom))) || savedChelle
      : null;
    state.chelle = chosenChelle;
    state.chelleId = chosenChelle ? chosenChelle.id : Number(item.chelle_id || 0);
    state.shom = String(item.shom_chelle || (chosenChelle ? chosenChelle.shom : '') || '');
    chelleSelect.value = chosenChelle && chosenChelle.id ? String(chosenChelle.id) : '';
    hamChelleInput.value = item.ham_chelle || '';
    buildPodOptions(machine, state.chelleId, item.ham_pod || '');
    podSelect.value = item.ham_pod || '';
    kalaSelect.value = item.kala_id ? String(item.kala_id) : '';
    metrInput.value = item.metr != null ? String(item.metr) : '';
    weightInput.value = item.weight != null ? String(item.weight) : '';
    tarInput.value = item.tar_percent != null ? String(item.tar_percent) : '50';
    podInput.value = item.pod_percent != null ? String(item.pod_percent) : '50';
    const tar = parseDecimalNumber(tarInput.value);
    const pod = parseDecimalNumber(podInput.value);
    state.formula = {
      tar_percent: Number.isFinite(tar) ? tar : 50,
      pod_percent: Number.isFinite(pod) ? pod : 50,
      source: 'manual',
      configured: true,
    };
    updateResubmitBanner();
    updateTagheCard();
    updateFormulaNote();
    updatePreview();
    updateStock();
  }

  function cancelResubmit() {
    state.resubmit = null;
    updateResubmitBanner();
    resetForm();
  }

  /* «ورود از اکسل»: place one row via the normal machine logic; never submits. */
  function applyExcelRow(row, opts) {
    return applyExcelRowToEntry({
      state,
      clearError,
      applyMachine,
      refreshRefs: () => refsRefresher.refresh(),
      metrInput,
      weightInput,
      updatePreview,
      persistDraft,
    }, row, opts);
  }

  function bulkSubmitExcelRows(rows) {
    return bulkSubmitExcelRowsToEntry({
      state, db, ctx, applyRow: applyExcelRow, readForm, isConfigured, reset: resetForm, refresh,
    }, rows);
  }

  function focusMachine() {
    try {
      machineInput.focus({ preventScroll: true });
    } catch (err) {
      /* focus is best-effort */
    }
  }

  /* ---------------------------------------------------------------- events */

  function handleMachineInput() {
    const canonical = normalizeMachineNumber(machineInput.value);
    if (canonical === state.machine) return;
    applyMachine(canonical);
    if (canonical && !state.resubmit) refsRefresher.refresh();
  }

  bindEntryEvents({
    form,
    machineInput,
    kalaSelect,
    chelleSelect,
    podSelect,
    hamChelleInput,
    tarInput,
    podInput,
    metrInput,
    weightInput,
    skipPrintInput,
    formulaConfirmInput,
    printDraftButton,
    cancelResubmitButton: $('cancel-resubmit'),
    state,
    handleMachineInput,
    applyFormula,
    updateStock,
    updatePreview,
    updateFormulaNote,
    updateTagheCard,
    selectChelle,
    onSubmit,
    printCurrent,
    cancelResubmit,
    persistDraft,
  });

  refresh();

  return {
    element,
    refresh,
    startResubmit,
    cancelResubmit,
    reset: resetForm,
    applyExcelRow,
    bulkSubmitExcelRows,
    focusMachine,
    isResubmitting: () => Boolean(state.resubmit),
  };
}
