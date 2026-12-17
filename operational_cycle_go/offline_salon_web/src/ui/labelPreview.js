/* Label preview markup mirrored from operational_cycle_go/web/src/LabelPrint.jsx. */
export const DEFAULT_LABEL_HEADER = 'بافندگی پرگل';

function renderFakeBarcode(container, code) {
  container.textContent = '';
  const text = String(code || '-');
  for (let i = 0; i < text.length; i += 1) {
    const bar = document.createElement('i');
    container.appendChild(bar);
  }
}

export function createLabelPreview() {
  const element = document.createElement('div');
  element.className = 'label-preview';
  element.innerHTML = [
    '<h3></h3>',
    '<div><span>کد طاقه:</span><b data-field="id"></b></div>',
    '<div><span>متراژ:</span><b data-field="metr"></b></div>',
    '<div><span>وزن:</span><b data-field="weight"></b></div>',
    '<div><span>همبافت چله:</span><b data-field="hamChelle"></b></div>',
    '<div><span>همبافت پود:</span><b data-field="hamPod"></b></div>',
    '<div><span>شماره چله:</span><b data-field="shomChelle"></b></div>',
    '<div class="fake-barcode"></div>',
  ].join('');

  const title = element.querySelector('h3');
  const barcode = element.querySelector('.fake-barcode');
  const fields = {};
  element.querySelectorAll('[data-field]').forEach((node) => {
    fields[node.getAttribute('data-field')] = node;
  });

  function update(data = {}, header = DEFAULT_LABEL_HEADER) {
    title.textContent = String(header || '');
    fields.id.textContent = data.id ? String(data.id) : '-';
    fields.metr.textContent = data.metr ? String(data.metr) : '-';
    fields.weight.textContent = data.weight ? String(data.weight) : '-';
    fields.hamChelle.textContent = data.hamChelle ? String(data.hamChelle) : '-';
    fields.hamPod.textContent = data.hamPod ? String(data.hamPod) : '-';
    fields.shomChelle.textContent = data.shomChelle ? String(data.shomChelle) : '-';
    renderFakeBarcode(barcode, data.id);
  }

  update({}, DEFAULT_LABEL_HEADER);
  return { element, update };
}
