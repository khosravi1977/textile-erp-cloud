/* Option-list rendering for the «ثبت طاقه» form (kept out of entryForm.js for
 * the 800-line limit). Each helper rebuilds one select/datalist in place. */
import { sameText } from './formulaHelper.js';
import { podLabel, chelleLabel } from './entryFormParts.js';

function placeholderOption(label) {
  const option = document.createElement('option');
  option.value = '';
  option.textContent = label;
  return option;
}

export function renderMachineList(machineList, machines) {
  machineList.textContent = '';
  for (const record of machines) {
    if (!record.machine) continue;
    const option = document.createElement('option');
    option.value = record.machine;
    machineList.appendChild(option);
  }
}

export function renderProducts(kalaSelect, products) {
  const current = kalaSelect.value;
  kalaSelect.textContent = '';
  kalaSelect.appendChild(placeholderOption('انتخاب کنید'));
  for (const product of products) {
    if (!product.id) continue;
    const option = document.createElement('option');
    option.value = String(product.id);
    option.textContent = product.name;
    kalaSelect.appendChild(option);
  }
  if (current) kalaSelect.value = current;
}

export function renderChelleOptions(chelleSelect, list, currentId) {
  const current = String(currentId || '');
  chelleSelect.textContent = '';
  chelleSelect.appendChild(placeholderOption('انتخاب کنید'));
  for (const chelle of list) {
    const option = document.createElement('option');
    option.value = String(chelle.id);
    option.textContent = chelleLabel(chelle);
    chelleSelect.appendChild(option);
  }
  chelleSelect.value = current;
}

export function renderPodOptions(podSelect, list) {
  const current = podSelect.value;
  podSelect.textContent = '';
  podSelect.appendChild(placeholderOption(list.length ? 'انتخاب کنید' : 'هم‌بافت پودی موجود نیست'));
  for (const option of list) {
    const node = document.createElement('option');
    node.value = option.hambaft;
    node.textContent = podLabel(option);
    if (option.selectable === false) node.disabled = true;
    podSelect.appendChild(node);
  }
  if (current && list.some((option) => sameText(option.hambaft, current) && option.selectable !== false)) {
    podSelect.value = current;
  } else {
    podSelect.value = '';
  }
}
