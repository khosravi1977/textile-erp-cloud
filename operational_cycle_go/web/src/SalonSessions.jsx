import React, { useEffect, useState, useCallback, useRef } from 'react';

const path = '/offline-salon/sessions';
const format = value => Number(value).toLocaleString('fa-IR');

export default function SalonSessions({ api, install = false }) {
  const [data, setData] = useState(null);
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const request = useRef(0);
  const refresh = useCallback(async () => {
    const generation = ++request.current;
    try {
      const result = await api(path);
      if (generation !== request.current) return;
      setData(result);
      setError('');
    } catch (failure) {
      if (generation !== request.current) return;
      setData(null);
      setError(failure.message || 'ارتباط با مدیریت نشست‌ها برقرار نشد.');
    }
  }, [api]);

  useEffect(() => {
    refresh();
    const timer = setInterval(refresh, 30000);
    return () => { clearInterval(timer); request.current++; };
  }, [refresh]);

  async function pause(entry) {
    const target = entry ? `نشست دستگاه ${entry.device_id.slice(-8)}` : data.manager ? 'همه نشست‌های این شرکت، از جمله کاربران دیگر' : 'همه نشست‌های خودتان';
    if (!window.confirm(`درخواست توقف برای ${target} ثبت شود؟ صف ارسال و رزروها باقی می‌مانند.`)) return;
    setBusy(true);
    setMessage('');
    try {
      const result = await api(path, { method: 'POST', body: entry ? { action: 'pause', session_id: entry.session_id } : { action: 'pause_all' } });
      setMessage(`درخواست توقف برای ${format(result.requested)} نشست ثبت شد. هر برنامه در ارتباط بعدی متوقف می‌شود.`);
      await refresh();
    } catch (failure) {
      setError(failure.message || 'درخواست توقف ثبت نشد.');
    } finally {
      setBusy(false);
    }
  }

  async function closeAll() {
    const target = data && data.manager ? 'همه نشست‌های این شرکت' : 'همه نشست‌های خودت';
    if (!window.confirm(`${target} به‌عنوان پایان شیفت بسته شوند؟ کدهای رزروشده و نخ اختصاص‌یافته آزاد نمی‌شوند.`)) return;
    setBusy(true);
    setMessage('');
    try {
      const result = await api(path, { method: 'POST', body: { action: 'close_all' } });
      setMessage(`${format(result.closed)} نشست پایان شیفت بسته شد. کدها و نخ رزروشده آزاد نشد.`);
      await refresh();
    } catch (failure) {
      setError(failure.message || 'بستن نشست‌های پایان شیفت انجام نشد.');
    } finally {
      setBusy(false);
    }
  }

  async function resolveQueue(deviceID) {
    const note = window.prompt('نتیجهٔ بررسی صف این دستگاه و مسئول پیگیری را بنویسید:');
    if (note === null) return;
    if (note.trim().length < 3) {
      setError('توضیح بررسی باید حداقل ۳ کاراکتر باشد.');
      return;
    }
    if (!window.confirm('این بررسی در دفتر ثبت می‌شود و هشدار صف دستگاه برداشته می‌شود. صف محلی دستگاه حذف نمی‌شود. ادامه می‌دهید؟')) return;
    setBusy(true);
    setMessage('');
    setError('');
    try {
      await api(path, { method: 'POST', body: { action: 'resolve_queue', device_id: deviceID, note: note.trim() } });
      setMessage('بررسی صف دستگاه ثبت شد و هشدار آن برداشته شد.');
      await refresh();
    } catch (failure) {
      setError(failure.message || 'ثبت بررسی صف دستگاه انجام نشد.');
    } finally {
      setBusy(false);
    }
  }

  async function closeStale() {
    if (!window.confirm('نشست‌هایی که بیش از دو دقیقه ارتباط نداشته‌اند بسته شوند؟ کدها و نخ رزروشده آزاد نمی‌شوند.')) return;
    setBusy(true);
    setMessage('');
    try {
      const result = await api(path, { method: 'POST', body: { action: 'close_stale' } });
      setMessage(`${format(result.closed)} نشست قطع‌شده بسته شد.`);
      await refresh();
    } catch (failure) {
      setError(failure.message || 'بستن نشست‌های قطع‌شده انجام نشد.');
    } finally {
      setBusy(false);
    }
  }

  const prefix = window.location.pathname.startsWith('/operational/') ? '/operational' : '';
  const queueText = entry => entry.queue_blocked
    ? `${format(Number(entry.queue_pending || 0) + Number(entry.queue_sending || 0))} در صف · ${format(entry.queue_rejected || 0)} ردشده`
    : 'بدون صف باز';
  return <section className="panel salon-sessions" aria-label="مدیریت اپ‌های آفلاین سالن">
    <div className="salon-sessions-head">
      <h3>مدیریت اپ‌های آفلاین سالن</h3>
      <div className="salon-sessions-tools">
        {install && <button type="button" className="primary" disabled={busy} onClick={() => window.location.assign(`${prefix}/offline-salon/?install=1`)}>باز کردن یا نصب اپ آفلاین سالن</button>}
        <button type="button" disabled={busy} onClick={refresh}>تازه‌سازی نشست‌ها</button>
      </div>
    </div>
    {message && <p role="status">{message}</p>}
    {error && <p role="alert">{error}</p>}
    {!data && !error && <p>در حال دریافت وضعیت دستگاه‌ها…</p>}
    {data && <>
      <p><strong>{format(data.recent_devices)} دستگاه با ارتباط اخیر</strong> در {format(data.window_seconds)} ثانیه گذشته · {data.manager ? 'همه کاربران این شرکت' : 'نشست‌های شما'}</p>
      <p>برنامه‌های قطع‌شده یا نسخه‌های قدیمی ممکن است باز باشند. توقف در ارتباط بعدیِ نسخه به‌روز انجام می‌شود و کدها و نخ رزروشده را آزاد نمی‌کند.</p>
      {data.queue_blocked_device_count > 0 && <div role="alert">
        <p>پایان شیفت مسدود است: {format(data.queue_blocked_device_count)} دستگاه صف محلی یا کد ردشدهٔ بررسی‌نشده دارد.
          ابتدا صف دستگاه‌ها را همگام و ردشده‌ها را بررسی کنید.</p>
        <ul>{(data.queue_blocked_devices || []).map(entry => <li key={entry.device_id}>
          دستگاه <bdi dir="ltr">{String(entry.device_id).slice(-8)}</bdi> · {entry.username} ·
          {' '}{format(Number(entry.queue_pending || 0) + Number(entry.queue_sending || 0))} در صف ·
          {' '}{format(entry.queue_rejected || 0)} ردشده
          {' '}<button type="button" disabled={busy} onClick={() => resolveQueue(entry.device_id)}>ثبت بررسی</button>
        </li>)}</ul>
      </div>}
      {data.sessions.filter(entry => !entry.stale).length > 0 && <div className="table-wrap"><table>
        <thead><tr><th>دستگاه</th><th>کاربر</th><th>آخرین ارتباط</th><th>وضعیت نشست</th><th>صف محلی</th><th>مدیریت</th></tr></thead>
        <tbody>{data.sessions.filter(entry => !entry.stale).map(entry => <tr key={entry.session_id}>
          <td><bdi dir="ltr">{entry.device_id.slice(-8)}</bdi></td><td>{entry.username}</td>
          <td>{new Date(entry.last_seen_at).toLocaleString('fa-IR')}</td>
          <td>{entry.stopping ? 'در انتظار توقف' : entry.active ? 'ارتباط اخیر' : 'اتصال نامشخص'}</td>
          <td>{queueText(entry)}</td>
          <td><button type="button" disabled={busy || entry.stopping} onClick={() => pause(entry)}>توقف نشست</button></td>
        </tr>)}</tbody>
      </table></div>}
      {data.sessions.filter(entry => entry.stale).length > 0 && <details>
        <summary>{format(data.sessions.filter(entry => entry.stale).length)} نشست بدون ارتباط اخیر؛ این‌ها «برنامهٔ فعال» نیستند</summary>
        <p>این نشست‌ها بسته نشده‌اند چون برنامه بدون خداحافظی بسته شده یا نسخهٔ قدیمی بوده است. کدها و نخ رزروشده با بستن آن‌ها آزاد نمی‌شود.</p>
        <div className="table-wrap"><table>
          <thead><tr><th>دستگاه</th><th>کاربر</th><th>آخرین ارتباط</th></tr></thead>
          <tbody>{data.sessions.filter(entry => entry.stale).map(entry => <tr key={entry.session_id}>
            <td><bdi dir="ltr">{entry.device_id.slice(-8)}</bdi></td><td>{entry.username}</td>
            <td>{new Date(entry.last_seen_at).toLocaleString('fa-IR')}</td>
          </tr>)}</tbody>
        </table></div>
        {data.manager && <button type="button" disabled={busy} onClick={closeStale}>بستن نشست‌های قطع‌شده</button>}
      </details>}
      <div className="salon-sessions-actions">
        {data.sessions.filter(entry => !entry.stale && !entry.stopping).length > 0 && <button type="button" disabled={busy} onClick={() => pause(null)}>
          {data.manager ? 'توقف همه نشست‌های شرکت' : 'توقف همه نشست‌های من'}
        </button>}
        <button type="button" disabled={busy || data.queue_blocked_device_count > 0} onClick={closeAll}>بستن نشست‌ها با پایان شیفت</button>
      </div>
    </>}
  </section>;
}
