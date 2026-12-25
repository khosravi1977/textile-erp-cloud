import React, { useEffect, useRef } from 'react';
import JsBarcode from 'jsbarcode';

export const DEFAULT_LABEL_HEADER = 'بافندگی پرگل';

function escapeHtml(value) {
  return String(value ?? '').replace(/[&<>"']/g, ch => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#039;' }[ch]));
}

export function LabelPreview({ data, header = DEFAULT_LABEL_HEADER }) {
  const barcodeRef = useRef(null);
  const code = String(data.id || '').trim();
  useEffect(() => {
    const svg = barcodeRef.current;
    if (!svg) return;
    svg.innerHTML = '';
    if (!code) return;
    try {
      JsBarcode(svg, code, { format: 'CODE128', width: 1.4, height: 54, displayValue: false, margin: 0, background: '#ffffff', lineColor: '#000000' });
    } catch {
      svg.innerHTML = '';
    }
  }, [code]);
  return <div className="label-preview">
    <h3>{header || '\u00a0'}</h3>
    <div><span>کد طاقه:</span><b>{data.id || '-'}</b></div>
    <div><span>متراژ:</span><b>{data.metr || '-'}</b></div>
    <div><span>وزن:</span><b>{data.weight || '-'}</b></div>
    <div><span>همبافت چله:</span><b>{data.hamChelle || '-'}</b></div>
    <div><span>همبافت پود:</span><b>{data.hamPod || '-'}</b></div>
    <div><span>شماره چله:</span><b>{data.shomChelle || '-'}</b></div>
    <div className="label-barcode"><svg ref={barcodeRef} role="img" aria-label={code ? `بارکد ${code}` : 'بارکد'} /></div>
    <div className="label-code">{code || '-'}</div>
  </div>;
}

export function LabelHeaderPicker({ value, options = [], onChange, onAdd, saving = false }) {
  const known = options.some(item => item.name === value);
  return <div className="label-header-editor">
    <label className="lookup-field">
      <span className="lookup-head">
        <span>عنوان هدر لیبل</span>
        <button type="button" className="lookup-add" title="افزودن عنوان جدید" onClick={onAdd} disabled={saving}>+</button>
      </span>
      <select value={value ?? ''} onChange={e => onChange(e.target.value)} disabled={saving}>
        <option value="">بدون نام</option>
        {!known && value ? <option value={value}>{value}</option> : null}
        {options.map(item => <option key={item.id} value={item.name}>{item.name}</option>)}
      </select>
      <small className="field-hint">{saving ? 'در حال ذخیره...' : 'فقط عنوان بالای لیبل تغییر می‌کند؛ اندازه و اطلاعات لیبل ثابت است. «بدون نام» یعنی چاپ بدون عنوان.'}</small>
    </label>
  </div>;
}

export function printLabel(data, header = DEFAULT_LABEL_HEADER) {
  if (!data.id) { alert('کد طاقه مشخص نیست'); return; }

  const html = `<!doctype html><html lang="fa" dir="rtl"><head><meta charset="UTF-8"><title>لیبل ${data.id}</title><style>
@page { size: 50mm 80mm; margin: 0; } * { box-sizing: border-box; }
html, body { width: 50mm; height: 80mm; margin: 0; background: #fff; color: #000; font-family: Tahoma, Arial, sans-serif; overflow: hidden; }
.label { width: 50mm; height: 80mm; border: 1.1mm solid #000; display: flex; flex-direction: column; }
h1 { margin: 0; height: 9mm; line-height: 8.5mm; text-align: center; font-size: 19px; font-weight: 900; border-bottom: .5mm solid #000; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
table { width: 100%; border-collapse: collapse; table-layout: fixed; } td { border-bottom: .4mm solid #000; padding: 0 1.2mm; height: 7mm; overflow: hidden; white-space: nowrap; }
td.label-cell { width: 44%; text-align: right; font-size: 12px; font-weight: 900; } td.value-cell { text-align: center; font-size: 18px; font-weight: 900; direction: ltr; }
tr.big td.value-cell { font-size: 20px; } .barcode-box { flex: 1; min-height: 19mm; display: flex; align-items: center; justify-content: center; padding: 1mm 1.5mm 0; }
#barcode { width: 45mm; height: 18mm; } .code { text-align: center; font-size: 12px; font-weight: 900; height: 6mm; line-height: 5mm; }
</style></head><body><div class="label"><h1>${escapeHtml(header)}</h1><table>
<tr class="big"><td class="label-cell">کد طاقه:</td><td class="value-cell">${escapeHtml(data.id)}</td></tr>
<tr class="big"><td class="label-cell">متراژ:</td><td class="value-cell">${escapeHtml(data.metr || '-')}</td></tr>
<tr class="big"><td class="label-cell">وزن:</td><td class="value-cell">${escapeHtml(data.weight || '-')}</td></tr>
<tr><td class="label-cell">همبافت چله:</td><td class="value-cell">${escapeHtml(data.hamChelle || '-')}</td></tr>
<tr><td class="label-cell">همبافت پود:</td><td class="value-cell">${escapeHtml(data.hamPod || '-')}</td></tr>
<tr><td class="label-cell">شماره چله:</td><td class="value-cell">${escapeHtml(data.shomChelle || '-')}</td></tr>
</table><div class="barcode-box"><svg id="barcode"></svg></div><div class="code">${escapeHtml(data.id)}</div></div></body></html>`;

  const win = window.open('', '_blank', 'width=520,height=820');
  win.document.write(html);
  win.document.close();

  setTimeout(() => {
    const svg = win.document.getElementById('barcode');
    try { JsBarcode(svg, String(data.id), { format: 'CODE128', width: 1.35, height: 55, displayValue: false, margin: 0, background: '#fff', lineColor: '#000' }); } catch { win.document.querySelector('.barcode-box').textContent = String(data.id); }
    win.focus();
    win.print();
  }, 250);
}
