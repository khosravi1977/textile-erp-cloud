import React, { useEffect, useState } from 'react';

export default function SalonRollSearch({ api, refreshKey, renderRows, children }) {
  const [code, setCode] = useState('');
  const [search, setSearch] = useState(null);
  const [result, setResult] = useState(null);

  useEffect(() => {
    if (!search) return;
    let active = true;
    const query = new URLSearchParams({ roll_code: search.code });
    api(`/salon?${query}`)
      .then(rows => { if (active) setResult({ search, refreshKey, rows }); })
      .catch(err => { if (active) setResult({ search, refreshKey, error: err.message }); });
    return () => { active = false; };
  }, [api, search, refreshKey]);

  const current = result?.search === search && result.refreshKey === refreshKey ? result : null;
  return <>
    <form className="filters" onSubmit={event => {
      event.preventDefault();
      if (code.trim()) setSearch({ code: code.trim() });
    }}>
      <label><span>کد طاقه (جست‌وجو در همه ثبت‌ها)</span><input inputMode="numeric" value={code} onChange={event => setCode(event.target.value)} placeholder="مثلاً ۱۶۰" /></label>
      <button type="submit" disabled={!code.trim()}>جست‌وجوی طاقه</button>
      {search && <button type="button" onClick={() => { setCode(''); setSearch(null); }}>بازگشت به فهرست اخیر</button>}
    </form>
    {!search ? children
      : !current ? <div className="empty" role="status">در حال جست‌وجوی طاقه {search.code}...</div>
        : current.error ? <div className="empty" role="alert">{current.error}</div>
          : current.rows.length === 0 ? <div className="empty" role="status">طاقه‌ای با کد {search.code} پیدا نشد.</div>
            : renderRows(current.rows)}
  </>;
}
