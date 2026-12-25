import React, { useEffect, useState } from 'react';

export default function ChelleBeamSelect({ api, form, set }) {
  const { id, pich_id: warperID, beam_exit_id: exitID, kod_navard_id: beamID, saved_beam: savedBeam } = form;
  const [result, setResult] = useState(null);
  const [revision, setRevision] = useState(0);

  useEffect(() => {
    if (!warperID) return;
    let active = true;
    const params = new URLSearchParams({ pich_id: warperID, chelle_id: id || 0 });
    api(`/chelle/returnable-beams?${params}`)
      .then(rows => { if (active) setResult({ id, warperID, revision, rows }); })
      .catch(() => { if (active) setResult({ id, warperID, revision, error: true }); });
    return () => { active = false; };
  }, [api, id, warperID, revision]);

  const current = result && result.id === id && result.warperID === warperID && result.revision === revision ? result : null;
  const options = current?.rows || [];
  const saved = savedBeam && Number(savedBeam.warperID) === Number(warperID) ? savedBeam : null;
  const value = exitID ? (options.some(item => item.exit_id === exitID) ? exitID : '') : saved && beamID === saved.id ? 'saved' : '';
  const placeholder = !warperID ? 'ابتدا چله‌پیچ را انتخاب کنید'
    : !current ? 'در حال دریافت نوردها...'
      : current.error ? 'دریافت فهرست انجام نشد'
        : !options.length ? 'نوردی در انتظار برگشت نیست' : 'انتخاب کنید';

  return <label className="lookup-field">
    <span className="lookup-head">
      <span title="کد نورد">کد نورد</span>
      {warperID && current && <button type="button" className="lookup-mini" title="بروزرسانی فهرست نوردها" onClick={() => setRevision(count => count + 1)}>بروزرسانی</button>}
    </span>
    <select value={value} disabled={!saved && !options.length} onChange={event => {
      const selected = event.target.value;
      const item = options.find(row => String(row.exit_id) === selected);
      set('kod_navard_id', selected === 'saved' ? saved.id : (item?.beam_id || 0));
      set('beam_exit_id', item?.exit_id || 0);
    }}>
      <option value="">{placeholder}</option>
      {saved && <option value="saved">{saved.code} — ثبت‌شده روی این چله</option>}
      {options.map(item => <option key={item.exit_id} value={item.exit_id}>
        {[item.beam, item.date && `خروج ${item.date}`, item.description].filter(Boolean).join(' — ')}
      </option>)}
    </select>
  </label>;
}
