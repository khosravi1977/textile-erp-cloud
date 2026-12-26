import React, { useEffect, useState } from 'react';
import { draftFromBasicDataForm, emitJojoOutcome, confirmJojoDelete } from './jojoBridge.js';

export default function BasicDataManager({ basicDefs, lookups, refresh, notify, request, onJojoContext }) {
  const [values, setValues] = useState({});
  const [editValues, setEditValues] = useState({});
  const [activeKind, setActiveKind] = useState('');
  const [activeEdit, setActiveEdit] = useState(null);

  useEffect(() => {
    if (typeof onJojoContext !== 'function') return;
    if (activeEdit) {
      const name = Object.prototype.hasOwnProperty.call(editValues, activeEdit.key)
        ? editValues[activeEdit.key]
        : activeEdit.originalName;
      onJojoContext(draftFromBasicDataForm(activeEdit.kind, name, { id: activeEdit.id, original_name: activeEdit.originalName }));
      return;
    }
    if (activeKind) {
      onJojoContext(draftFromBasicDataForm(activeKind, values[activeKind]));
      return;
    }
    onJojoContext(null);
  }, [activeEdit, activeKind, editValues, onJojoContext, values]);

  useEffect(() => () => { if (typeof onJojoContext === 'function') onJojoContext(null); }, [onJojoContext]);

  const clearInlineEdit = (key) => {
    setEditValues(current => {
      if (!Object.prototype.hasOwnProperty.call(current, key)) return current;
      const next = { ...current };
      delete next[key];
      return next;
    });
    setActiveEdit(current => (current && current.key === key ? null : current));
  };

  const beginEdit = (kind, item) => {
    const key = `${kind}:${item.id}`;
    setEditValues({ [key]: item.name || '' });
    setActiveEdit({ key, kind, id: Number(item.id), originalName: String(item.name || '') });
  };

  const add = async (kind) => {
    try {
      await request(`/basic/${kind}`, { method: 'POST', body: { name: values[kind] || '' } }); emitJojoOutcome('initial', 'create');
      setValues(current => ({ ...current, [kind]: '' }));
      await refresh();
      notify('اطلاعات اولیه ثبت شد');
    } catch (err) {
      notify(err.message || 'ثبت اطلاعات اولیه انجام نشد');
    }
  };

  const saveEdit = async (kind, item) => {
    const key = `${kind}:${item.id}`;
    const name = String(editValues[key] ?? item.name).trim();
    if (!name) {
      notify('نام را وارد کنید');
      return;
    }
    try {
      await request(`/basic/${kind}`, { method: 'PUT', body: { id: Number(item.id), name } }); emitJojoOutcome('initial', 'update');
      clearInlineEdit(key);
      await refresh();
      notify('نام اطلاعات اولیه ویرایش شد');
    } catch (err) {
      notify(err.message || 'ویرایش اطلاعات اولیه انجام نشد');
    }
  };

  const remove = async (kind, item) => {
    if (!window.confirm(`«${item.name}» از فهرست حذف شود؟ این گزینه بایگانی می‌شود و سوابق قبلی حفظ می‌شوند.`)) return;
    if (!(await confirmJojoDelete(request, '/initial', { ...item, kind }))) return;
    try {
      await request(`/basic/${kind}`, { method: 'DELETE', body: { id: Number(item.id) } }); emitJojoOutcome('initial', 'delete');
      await refresh();
      notify('گزینه از فهرست انتخاب بایگانی شد؛ سوابق محفوظ‌اند');
    } catch (err) {
      notify(err.message || 'حذف اطلاعات اولیه انجام نشد');
    }
  };

  return <>
    <p className="basic-info-help">با ویرایش نام، نام جدید در سوابق مرتبط هم اعمال می‌شود. حذف، گزینه را از فهرست انتخاب کنار می‌گذارد و اطلاعات تاریخی را حفظ می‌کند؛ افزودن دوبارهٔ همان نام، آن را بازمی‌گرداند.</p>
    <div className="grid two">{basicDefs.map(([kind, title]) => <section className="panel" key={kind}>
      <h2>{title}</h2>
      <div className="row"><input value={values[kind] || ''} onChange={e => setValues(current => ({ ...current, [kind]: e.target.value }))} onFocus={() => setActiveKind(kind)} placeholder={`ثبت ${title}`} /><button onClick={() => add(kind)}>ثبت</button></div>
      <div className="chips">{(lookups[kind] || []).map(item => {
        const key = `${kind}:${item.id}`;
        const isEditing = Object.prototype.hasOwnProperty.call(editValues, key);
        return <div className="basic-chip" key={item.id}>
          {isEditing
            ? <input aria-label={`نام جدید برای ${item.name}`} value={editValues[key]} onChange={e => setEditValues(current => ({ ...current, [key]: e.target.value }))} onKeyDown={e => { if (e.key === 'Enter') saveEdit(kind, item); if (e.key === 'Escape') clearInlineEdit(key); }} />
            : <span>{item.name}</span>}
          <div className="basic-chip-actions">
            {isEditing
              ? <>
                <button type="button" onClick={() => saveEdit(kind, item)}>ذخیره</button>
                <button type="button" onClick={() => clearInlineEdit(key)}>لغو</button>
              </>
              : <button type="button" aria-label={`ویرایش ${item.name}`} title="ویرایش" onClick={() => beginEdit(kind, item)}>ویرایش</button>}
            <button type="button" className="danger" aria-label={`حذف ${item.name}`} title="حذف" onClick={() => remove(kind, item)}>حذف</button>
          </div>
        </div>;
      })}</div>
    </section>)}</div>
  </>;
}
