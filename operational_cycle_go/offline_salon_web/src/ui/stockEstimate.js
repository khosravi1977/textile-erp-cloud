/* Offline stock estimate: reference snapshot balance minus local rolls captured
 * after the snapshot was loaded. The server remains authoritative. */
import { sameText } from './formulaHelper.js';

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
  return sameText(roll.machine, chelle.machine) && sameText(rollShom, chelleShom);
}

function consumedBy(rolls, chelle, sinceMs, statuses) {
  return (rolls || []).filter((roll) => {
    if (!roll || !statuses.has(String(roll.status))) return false;
    if (!sameChelleRoll(roll, chelle)) return false;
    const capturedMs = Date.parse(roll.captured_at || '');
    if (Number.isFinite(sinceMs)) {
      return Number.isFinite(capturedMs) ? capturedMs >= sinceMs : false;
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
    total += (weight * percent) / 100;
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
  const weftUsed = sumConsumption(rows, 'pod_percent');

  const pod = (podOptions || []).map((option) => {
    const hambaft = String(option.hambaft ?? '');
    const base = Number(option.available ?? option.balance ?? 0);
    const used = rows
      .filter((row) => sameText(row.ham_pod, hambaft))
      .reduce((acc, row) => {
        const weight = Number(row.weight);
        const percent = Number(row.pod_percent);
        if (!Number.isFinite(weight) || !Number.isFinite(percent)) return acc;
        return acc + (weight * percent) / 100;
      }, 0);
    return {
      hambaft,
      available: round3(Math.max(0, (Number.isFinite(base) ? base : 0) - used)),
      selectable: option.selectable !== false && base > 0,
    };
  });

  return {
    warpRemaining: Number.isFinite(warpBalance) ? round3(Math.max(0, warpBalance - warpUsed)) : null,
    weftRemaining: Number.isFinite(weftBalance) ? round3(Math.max(0, weftBalance - weftUsed)) : null,
    pod,
  };
}
