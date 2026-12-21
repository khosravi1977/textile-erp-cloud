import { sameText } from './formulaHelper.js';
import { canonicalMachine } from '../db/refs.js';

const CONSUMING_STATUSES = new Set(['pending', 'sending', 'synced']);
const UNSYNCED_STATUSES = new Set(['pending', 'sending']);

function round3(value) {
  const n = Number(value);
  if (!Number.isFinite(n)) return 0;
  return Math.round(n * 1000) / 1000;
}

function sameChelleRoll(roll, chelle) {
  if (!roll || !chelle) return false;
  const rollChelleId = Number(roll.chelle_id);
  const chelleId = Number(chelle.chelle_id ?? chelle.id);
  if (rollChelleId > 0 && chelleId > 0) return rollChelleId === chelleId;
  const rollShom = roll.shom_chelle ?? roll.shom;
  const chelleShom = chelle.shom_chelle ?? chelle.shom;
  return canonicalMachine(roll.machine) === canonicalMachine(chelle.machine) && sameText(rollShom, chelleShom);
}

function consumedBy(rolls, chelle, sinceMs, statuses) {
  return (rolls || []).filter((roll) => {
    if (!roll || !statuses.has(String(roll.status))) return false;
    if (!sameChelleRoll(roll, chelle)) return false;
    if (UNSYNCED_STATUSES.has(String(roll.status))) return true;
    const capturedMs = Date.parse(roll.synced_at || roll.updated_at || roll.captured_at || '');
    if (Number.isFinite(sinceMs)) {
      return !Number.isFinite(capturedMs) || capturedMs >= sinceMs;
    }
    return true;
  });
}

function sumConsumption(rows, percentKey) {
  let total = 0;
  for (const row of rows) {
    const weight = Number(row.weight);
    const percent = Number(row[percentKey]);
    if (!Number.isFinite(weight) || !Number.isFinite(percent)) continue;
    total += Math.round(weight * percent / 100 * 100) / 100;
  }
  return total;
}

export function estimateStock({ chelle, podOptions = [], rolls = [], snapshotLoadedAt = '' } = {}) {
  if (!chelle) return { warpRemaining: null, weftRemaining: null, pod: [] };
  const sinceMs = Date.parse(snapshotLoadedAt || '');
  const counted = consumedBy(rolls, chelle, Number.isFinite(sinceMs) ? sinceMs : NaN, CONSUMING_STATUSES);
  const countedFallback = Number.isFinite(sinceMs) ? [] : consumedBy(rolls, chelle, NaN, UNSYNCED_STATUSES);
  const rows = Number.isFinite(sinceMs) ? counted : countedFallback;

  const warpBalance = Number(chelle.warp_balance ?? chelle.warp);
  const weftBalance = Number(chelle.weft_balance ?? chelle.weft);
  const warpUsed = sumConsumption(rows, 'tar_percent');
  const machine = canonicalMachine(chelle.machine);
  const machineRows = rows.filter((row) => canonicalMachine(row.machine) === machine);
  const weftUsed = sumConsumption(machineRows, 'pod_percent');
  const weftRemaining = Number.isFinite(weftBalance) ? round3(Math.max(0, weftBalance - weftUsed)) : null;

  const pod = (podOptions || []).filter((option) =>
    (!option.machine || canonicalMachine(option.machine) === machine) &&
    (!option.chelle_id || Number(option.chelle_id) === Number(chelle.chelle_id ?? chelle.id))
  ).map((option) => {
    const hambaft = String(option.hambaft ?? '');
    const base = Number(option.available ?? option.balance ?? 0);
    const used = sumConsumption(machineRows.filter((row) => sameText(row.ham_pod, hambaft)), 'pod_percent');
    const available = round3(Math.max(0, Math.min(weftRemaining ?? 0, (Number.isFinite(base) ? base : 0) - used)));
    return {
      hambaft,
      available,
      selectable: option.selectable !== false && option.selectable !== 0 && available > 0,
    };
  });

  return {
    warpRemaining: Number.isFinite(warpBalance) ? round3(Math.max(0, warpBalance - warpUsed)) : null,
    weftRemaining,
    pod,
  };
}

export function stockError(payload, context) {
  const { chelle } = context;
  if (!chelle || !sameText(chelle.shom_chelle, payload.shom_chelle) ||
      canonicalMachine(chelle.machine) !== canonicalMachine(payload.machine) ||
      (payload.chelle_id && Number(payload.chelle_id) !== Number(chelle.chelle_id))) {
    return { ok: false, code: 'CHELLE_MISMATCH', message: 'چله برای این ماشین در اطلاعات مبدا پیدا نشد؛ اطلاعات را تازه و چله را دوباره انتخاب کنید.' };
  }
  const estimate = estimateStock(context);
  const warp = payload.weight * payload.tar_percent / 100;
  const weft = payload.weight * payload.pod_percent / 100;
  const batch = estimate.pod.find((option) => sameText(option.hambaft, payload.ham_pod));
  const available = batch?.selectable ? batch.available : 0;
  const shortage = (title, required, remaining) => ({
    ok: false, code: 'STOCK_INSUFFICIENT',
    message: `${title} کافی نیست؛ نیاز ${required.toFixed(3)}، مانده ${(remaining ?? 0).toFixed(3)} کیلوگرم. تخصیص و اطلاعات مبدا را بررسی کنید.`,
  });
  if (!estimate.warpRemaining || warp > estimate.warpRemaining + 0.000001) {
    return shortage(`تار چله ${payload.shom_chelle}`, warp, estimate.warpRemaining);
  }
  if (!available || weft > available + 0.01) {
    return shortage(`پود ${payload.ham_pod} ماشین ${payload.machine}`, weft, available);
  }
  return null;
}
