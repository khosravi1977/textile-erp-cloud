import { useEffect, useState } from 'react';

export function salonEmpty() {
  return { metr: '', weight: '', machine: '', kala_id: '', ham_pod: '', ham_chelle: '', shom_chelle: '', chelle_id: '', user: 'admin', tar_percent: 50, pod_percent: 50, skip_print: false };
}

export function draftFromCrudForm(endpoint, form, editing) {
  const path = String(endpoint || '').replace(/^\/+/, '');
  const surface = path === 'nakh-khor' ? 'yarn-out' : path;
  const n = key => Number(form[key] || 0);
  if (surface === 'chelle') {
    return { surface, editing_id: editing ? n('id') : 0, shom_chelle: String(form.shom_chelle || ''), nakh_id: n('nakh_id'), weight: n('weight'), pich_id: n('pich_id'), mosh_id: n('mosh_id'), hambaft: String(form.hambaft || ''), kod_navard_id: n('kod_navard_id'), beam_exit_id: n('beam_exit_id') };
  }
  if (surface === 'gere') {
    return { surface, editing_id: editing ? n('id') : 0, gerezan_id: n('gerezan_id'), chelle_id: n('chelle_id'), machine: String(form.machine || '') };
  }
  if (surface === 'nakh-salon') {
    return { surface, editing_id: editing ? n('id') : 0, machine: String(form.machine || ''), ham_nakh: String(form.ham_nakh || ''), weight: n('weight'), chelle_id: n('chelle_id'), mosh_name: String(form.mosh_name || ''), nakh_name: String(form.nakh_name || ''), vor_khor: String(form.vor_khor || 'vorud') };
  }
  if (surface === 'nakh-vor') {
    return { surface, editing_id: editing ? n('id') : 0, hambaft: String(form.hambaft || ''), weight: n('weight'), mosh_id: n('mosh_id'), nakh_id: n('nakh_id') };
  }
  if (surface === 'yarn-out') {
    return { surface, editing_id: editing ? n('id') : 0, hambaft: String(form.hambaft || ''), weight: n('weight'), owner_mosh: String(form.owner_mosh || ''), mosh_name: String(form.mosh_name || ''), nakh_name: String(form.nakh_name || ''), destination_type: String(form.destination_type || 'warper') };
  }
  if (surface === 'empty-beam-out') {
    return { surface, editing_id: editing ? n('id') : 0, beam_id: n('beam_id'), warper_id: n('warper_id'), description: String(form.description || '') };
  }
  if (surface === 'expenses') {
    return { surface, editing_id: editing ? n('id') : 0, hazine_id: n('hazine_id'), operator_id: n('operator_id'), weaver_id: n('weaver_id'), mablagh: n('mablagh'), description: String(form.description || ''), sanad_no: String(form.sanad_no || ''), tarikh: String(form.tarikh || ''), pay_account: String(form.pay_account || ''), pay_account_name: String(form.pay_account_name || '') };
  }
  if (surface === 'spare-parts') {
    return { surface, editing_id: editing ? n('id') : 0, spare_part_id: n('spare_part_id'), part_name: String(form.part_name || ''), part_number: String(form.part_number || ''), quantity: n('quantity'), condition_status: String(form.condition_status || ''), vendor_name: String(form.vendor_name || ''), description: String(form.description || '') };
  }
  if (surface === 'v-kh-moto') {
    return { ...form, surface, editing_id: editing ? n('id') : 0 };
  }
  if (surface === 'machinery-services') {
    return { surface, editing_id: editing ? n('id') : 0, machinery_name: String(form.machinery_name || ''), service_date: String(form.service_date || ''), service_type_id: n('service_type_id'), spare_part_id: n('spare_part_id'), quantity: n('quantity'), description: String(form.description || ''), operator_name: String(form.operator_name || '') };
  }
  return { surface, ...form };
}

// Announces a successful post-save outcome for JoJo's per-surface memory.
// Only the canonical evaluation surface and action leave the form; record
// names, ids, amounts and server messages never pass through this event.
export function emitJojoOutcome(endpointOrSurface, action) {
  if (!['create', 'update', 'delete'].includes(action)) return false;
  if (typeof window === 'undefined' || typeof window.dispatchEvent !== 'function') return false;
  const raw = String(endpointOrSurface || '').trim().split('?')[0].replace(/\/+$/, '');
  const surface = draftFromCrudForm(raw, {}, false).surface;
  if (!surface) return false;
  window.dispatchEvent(new window.CustomEvent('jojo:outcome', { detail: { surface, action } }));
  return true;
}

const JOJO_DELETE_SURFACES = ['expenses', 'spare-parts', 'v-kh-moto', 'nakh-vor', 'yarn-out', 'empty-beam-out', 'machinery-services', 'chelle', 'gere', 'nakh-salon', 'salon', 'formulas', 'out-invoice', 'users', 'initial', 'waste'];

// Runs JoJo's read-only delete preflight for the supported CRUD surfaces.
// Any warning, or an unreachable supervisor, leaves the final choice to the user.
export async function confirmJojoDelete(api, endpoint, item) {
  const path = String(endpoint || '').trim().split('?')[0].replace(/\/+$/, '');
  const draft = draftFromCrudForm(path, item || {}, true);
  if (!JOJO_DELETE_SURFACES.includes(draft.surface)) return true;
  const id = Number((item && item.id) || 0);
  const payload = { ...draft, editing_id: id, delete: true, id };
  let response;
  try {
    response = await api('/operational-supervisor/evaluate', { method: 'POST', body: { surface: payload.surface, draft: payload } });
  } catch (err) {
    return window.confirm('جوجو: امکان بررسی این حذف وجود ندارد؛ نتیجه نامعلوم است.\n\nبا این حال حذف شود؟');
  }
  if (response && response.global_status === 'ALLOW' && !/(WARN|هشدار)/.test(response.summary_fa || '')) return true;
  if (!response || !response.global_status) {
    return window.confirm('جوجو: امکان بررسی این حذف وجود ندارد؛ نتیجه نامعلوم است.\n\nبا این حال حذف شود؟');
  }
  return window.confirm('جوجو: ' + (response.summary_fa || 'درباره این حذف هشدار وجود دارد.') + '\n\nبا این حال حذف شود؟');
}

export function draftFromUserForm(form) {
  return { surface: 'users', username: String(form.username || ''), role: String(form.role || 'operator'), editing_id: 0 };
}

export function draftFromWasteForm(form, editing) {
  const f = form || {};
  return { surface: 'waste', editing_id: editing ? Number(f.id || 0) : 0, machine: String(f.machine || ''), chelle_id: Number(f.chelle_id || 0), shom_chelle: String(f.shom_chelle || ''), waste_type: String(f.waste_type || ''), weight: Number(f.weight || 0), reason: String(f.reason || ''), description: String(f.description || ''), corrective_action: String(f.corrective_action || '') };
}

export function draftFromBasicDataForm(kind, name) {
  return { surface: 'initial', kind: String(kind || ''), name: String(name || ''), editing_id: 0, original_name: '' };
}

export function draftFromOutInvoiceForm(form, editing, loadingSession) {
  const f = form || {};
  return { surface: 'out-invoice', editing_id: editing ? 1 : 0, invoice_no: String(f.invoice_no || ''), sanad_no: String(f.sanad_no || ''), customer: String(f.customer || ''), kala: String(f.kala || ''), items: Array.isArray(f.items) ? f.items : [], old_invoice_no: String(f.old_invoice_no || ''), loading_session_token: (loadingSession && loadingSession.token) || '' };
}

export function initialSalonJojoState(salonDraft, emptyForm) {
  const draft = (salonDraft && salonDraft.form) || {};
  return {
    form: { ...emptyForm, ...draft },
    recent: draft.chelle_id ? [{
      chelle_id: Number(draft.chelle_id),
      shom_chelle: draft.shom_chelle || '',
      hambaft: draft.ham_chelle || '',
      restored: true,
    }] : [],
    podOptions: draft.ham_pod ? [{ hambaft: draft.ham_pod, restored: true }] : [],
    formulaConfigured: Boolean(salonDraft && salonDraft.formulaConfigured),
    formulaSource: String((salonDraft && salonDraft.formulaSource) || ''),
  };
}

// Keeps the read-only guide's in-memory draft/context at the app shell level
// without growing the already-size-capped App.jsx file.
export function useJoJoAppBridge(session) {
  const [jojoContext, setJojoContext] = useState(null);
  const [salonDraft, setSalonDraft] = useState(null);
  useEffect(() => {
    setJojoContext(null);
    setSalonDraft(null);
  }, [session]);
  return { jojoContext, setJojoContext, salonDraft, setSalonDraft };
}

export function useSalonJojoBridge({
  form, editing, formulaConfigured, formulaSource, salonDraft,
  onSalonDraft, onJojoContext, api, setRecent, setPodOptions,
}) {
  useEffect(() => {
    if (editing || typeof onSalonDraft !== 'function') return;
    onSalonDraft({ form, formulaConfigured, formulaSource });
  }, [form, formulaConfigured, formulaSource, editing, onSalonDraft]);

  useEffect(() => {
    if (typeof onJojoContext !== 'function') return;
    onJojoContext({
      surface: 'salon',
      machine: form.machine || '',
      chelle_id: Number(form.chelle_id || 0),
      kala_id: Number(form.kala_id || 0),
      ham_chelle: form.ham_chelle || '',
      ham_pod: form.ham_pod || '',
      shom_chelle: form.shom_chelle || '',
      weight: Number(form.weight || 0),
      metr: Number(form.metr || 0),
      tar_percent: Number(form.tar_percent || 0),
      pod_percent: Number(form.pod_percent || 0),
      formula_confirmed: formulaConfigured,
      editing_id: editing ? Number(form.id || 0) : 0,
    });
  }, [onJojoContext, editing, form.id, form.machine, form.chelle_id, form.kala_id, form.ham_chelle, form.ham_pod, form.shom_chelle, form.weight, form.metr, form.tar_percent, form.pod_percent, formulaConfigured]);

  useEffect(() => {
    if (!salonDraft || !form.machine) return undefined;
    let alive = true;
    api(`/salon/recent-chelles/${encodeURIComponent(form.machine)}`).then(data => {
      if (!alive) return;
      const loaded = Array.isArray(data.items) ? data.items : [];
      setRecent(previous => {
        const merged = [...loaded];
        previous.filter(item => item.restored).forEach(item => {
          if (!merged.some(candidate => Number(candidate.chelle_id) === Number(item.chelle_id))) merged.unshift(item);
        });
        return merged;
      });
    }).catch(() => {});
    if (form.chelle_id) {
      api(`/salon/pod-options/${encodeURIComponent(form.machine)}/${encodeURIComponent(form.chelle_id)}`).then(data => {
        if (!alive) return;
        const loaded = Array.isArray(data.items) ? data.items : [];
        setPodOptions(previous => {
          const merged = [...loaded];
          previous.filter(item => item.restored).forEach(item => {
            if (!merged.some(candidate => candidate.hambaft === item.hambaft)) merged.unshift(item);
          });
          return merged;
        });
      }).catch(() => {});
    }
    return () => { alive = false; };
  }, []);
}
