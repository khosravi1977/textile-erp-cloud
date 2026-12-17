/* 50x80mm label printing (CODE128) - mirrors operational_cycle_go/web/src/LabelPrint.jsx.
 * The barcode SVG is generated in the main window (JsBarcode) and injected into the
 * popup/iframe HTML, so the popup never needs to load a bundled module. */
import JsBarcode from 'jsbarcode';

export const DEFAULT_LABEL_HEADER = 'بافندگی پرگل';
const PRINT_CONTAINER_ID = 'print-label';

export function escapeHtml(value) {
  return String(value == null ? '' : value).replace(/[&<>"']/g, (ch) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#039;' }[ch]));
}

function buildBarcodeSvg(code) {
  try {
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('id', 'barcode');
    svg.setAttribute('xmlns', 'http://www.w3.org/2000/svg');
    JsBarcode(svg, String(code), {
      format: 'CODE128',
      width: 1.35,
      height: 55,
      displayValue: false,
      margin: 0,
      background: '#fff',
      lineColor: '#000',
    });
    return svg.outerHTML;
  } catch (err) {
    return '';
  }
}

export function buildLabelMarkup(data, header = DEFAULT_LABEL_HEADER, barcodeHtml = '') {
  const code = escapeHtml(data && data.id);
  const barcodeBox = barcodeHtml || `<span class="barcode-fallback">${code}</span>`;
  return [
    '<div class="label">',
    `<h1>${escapeHtml(header)}</h1>`,
    '<table>',
    `<tr class="big"><td class="label-cell">کد طاقه:</td><td class="value-cell">${code}</td></tr>`,
    `<tr class="big"><td class="label-cell">متراژ:</td><td class="value-cell">${escapeHtml(data && data.metr ? data.metr : '-')}</td></tr>`,
    `<tr class="big"><td class="label-cell">وزن:</td><td class="value-cell">${escapeHtml(data && data.weight ? data.weight : '-')}</td></tr>`,
    `<tr><td class="label-cell">همبافت چله:</td><td class="value-cell">${escapeHtml(data && data.hamChelle ? data.hamChelle : '-')}</td></tr>`,
    `<tr><td class="label-cell">همبافت پود:</td><td class="value-cell">${escapeHtml(data && data.hamPod ? data.hamPod : '-')}</td></tr>`,
    `<tr><td class="label-cell">شماره چله:</td><td class="value-cell">${escapeHtml(data && data.shomChelle ? data.shomChelle : '-')}</td></tr>`,
    `</table><div class="barcode-box">${barcodeBox}</div><div class="code">${code}</div>`,
    '</div>',
  ].join('');
}

const LABEL_CSS = [
  '@page { size: 50mm 80mm; margin: 0; } * { box-sizing: border-box; }',
  'html, body { width: 50mm; height: 80mm; margin: 0; background: #fff; color: #000; font-family: Tahoma, Arial, sans-serif; overflow: hidden; }',
  '.label { width: 50mm; height: 80mm; border: 1.1mm solid #000; display: flex; flex-direction: column; }',
  'h1 { margin: 0; height: 9mm; line-height: 8.5mm; text-align: center; font-size: 19px; font-weight: 900; border-bottom: .5mm solid #000; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }',
  'table { width: 100%; border-collapse: collapse; table-layout: fixed; } td { border-bottom: .4mm solid #000; padding: 0 1.2mm; height: 7mm; overflow: hidden; white-space: nowrap; }',
  'td.label-cell { width: 44%; text-align: right; font-size: 12px; font-weight: 900; } td.value-cell { text-align: center; font-size: 18px; font-weight: 900; direction: ltr; }',
  'tr.big td.value-cell { font-size: 20px; } .barcode-box { flex: 1; min-height: 19mm; display: flex; align-items: center; justify-content: center; padding: 1mm 1.5mm 0; }',
  '#barcode { width: 45mm; height: 18mm; } .barcode-fallback { font-size: 16px; font-weight: 900; direction: ltr; } .code { text-align: center; font-size: 12px; font-weight: 900; height: 6mm; line-height: 5mm; }',
].join('\n');

export function buildLabelHtml(data, header = DEFAULT_LABEL_HEADER) {
  const barcode = buildBarcodeSvg(data && data.id);
  const markup = buildLabelMarkup(data, header, barcode);
  return `<!doctype html><html lang="fa" dir="rtl"><head><meta charset="UTF-8"><title>لیبل ${escapeHtml(data && data.id)}</title><style>${LABEL_CSS}</style></head><body>${markup}</body></html>`;
}

function isStandaloneMobile() {
  try {
    const standalone = window.matchMedia && window.matchMedia('(display-mode: standalone)').matches;
    const narrow = window.matchMedia && window.matchMedia('(max-width: 820px)').matches;
    return Boolean(standalone && narrow);
  } catch (err) {
    return false;
  }
}

function printViaIframe(html) {
  try {
    const frame = document.createElement('iframe');
    frame.setAttribute('aria-hidden', 'true');
    frame.setAttribute('title', 'چاپ لیبل');
    frame.style.cssText = 'position:fixed;left:-10000px;top:0;width:0;height:0;border:0;';
    document.body.appendChild(frame);
    const doc = frame.contentWindow && frame.contentWindow.document;
    if (!doc) {
      frame.remove();
      return false;
    }
    doc.open();
    doc.write(html);
    doc.close();
    window.setTimeout(() => {
      try {
        frame.contentWindow.focus();
        frame.contentWindow.print();
      } catch (err) {
        /* ignore - document fallback already ran */
      }
      window.setTimeout(() => frame.remove(), 60000);
    }, 300);
    return true;
  } catch (err) {
    return false;
  }
}

function printViaDocument(markup) {
  let holder = document.getElementById(PRINT_CONTAINER_ID);
  if (!holder) {
    holder = document.createElement('div');
    holder.id = PRINT_CONTAINER_ID;
    holder.setAttribute('aria-hidden', 'true');
    document.body.appendChild(holder);
  }
  holder.innerHTML = markup;
  const cleanup = () => {
    window.setTimeout(() => {
      if (holder && holder.parentNode) holder.innerHTML = '';
    }, 500);
  };
  window.addEventListener('afterprint', cleanup, { once: true });
  window.setTimeout(() => {
    try {
      window.print();
    } catch (err) {
      /* ignore */
    }
    window.setTimeout(cleanup, 60000);
  }, 120);
  return true;
}

export function printLabel(data, header = DEFAULT_LABEL_HEADER) {
  if (!data || !data.id) {
    return false;
  }
  const html = buildLabelHtml(data, header);
  let win = null;
  if (!isStandaloneMobile()) {
    try {
      win = window.open('', '_blank', 'width=520,height=820');
    } catch (err) {
      win = null;
    }
  }
  if (win && win.document) {
    try {
      win.document.write(html);
      win.document.close();
      win.focus();
      window.setTimeout(() => {
        try {
          win.print();
        } catch (err) {
          /* ignore */
        }
      }, 250);
      return true;
    } catch (err) {
      /* fall through to iframe */
    }
  }
  if (printViaIframe(html)) return true;
  return printViaDocument(buildLabelMarkup(data, header, buildBarcodeSvg(data.id)));
}
