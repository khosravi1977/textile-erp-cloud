/* Offline stock estimate.
 *
 * The bootstrap snapshot carries `warp_balance` / `weft_balance` and per-ham_pod
 * balances at `snapshot_loaded_at`. Local rolls captured after that instant are
 * not included in the snapshot yet, so we subtract them here. Rolls captured
 * before the snapshot are already reflected in the server balances and must not
 * be subtracted twice.
 *
 * This is an estimate only: the server re-checks everything on sync. */

import { normalizeText, toPercent } from './formula.js';

const EPSILON = 1e-6;

function num(value) {
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : 0;
}

function clampZero(value) {
  if (!Number.isFinite(value) || value <= 0) return 0;
  return value;
}

function round3(value) {
  return Math.round(clampZero(value) * 1000) / 1000;
}

function capturedAtMs(roll) {
  const raw = roll && (roll.captured_at || roll.capturedAt || roll.created_at || roll.createdAt);
  if (!raw) return NaN;
  const parsed = Date.parse(raw);
  return Number.isFinite(parsed) ? parsed : NaN;
}

function isCountedRoll(roll) {
  if (!roll) return false;
  const status = String(roll.status || 'pending');
  return status !== 'rejected';
}

/* `chelle` is a ref_chelles row, `podOptions` are ref_pod_options rows for that
 * chelle, `rolls` are local rolls rows. Returns balances that never go below 0. */
export function estimateStock({ chelle, podOptions = [], rolls = [], snapshotLoadedAt = '' } = {}) {
  const chelleId = chelle && chelle.chelle_id != null ? Number(chelle.chelle_id) : null;
  const snapshotMs = snapshotLoadedAt ? Date.parse(snapshotLoadedAt) : NaN;
  const hasSnapshotCutoff = Number.isFinite(snapshotMs);

  const warpBase = clampZero(num(chelle && chelle.warp_balance));
  const weftBase = clampZero(num(chelle && chelle.weft_balance));
  const weftShortage = Math.max(0, num(chelle && chelle.weft_shortage));

  let warpUsed = 0;
  let weftUsed = 0;
  let counted = 0;
  const podUsed = new Map();

  for (const roll of Array.isArray(rolls) ? rolls : []) {
    if (!isCountedRoll(roll)) continue;
    if (chelleId != null && roll.chelle_id != null && Number(roll.chelle_id) !== chelleId) continue;
    if (hasSnapshotCutoff) {
      const capturedMs = capturedAtMs(roll);
      if (Number.isFinite(capturedMs) && capturedMs < snapshotMs) continue;
    }
    const weight = Math.max(0, num(roll.weight));
    const tarShare = toPercent(roll.tar_percent) / 100;
    const podShare = toPercent(roll.pod_percent) / 100;
    warpUsed += weight * tarShare;
    const podWeight = weight * podShare;
    weftUsed += podWeight;
    const key = normalizeText(roll.ham_pod);
    podUsed.set(key, (podUsed.get(key) || 0) + podWeight);
    counted += 1;
  }

  const warpBalance = clampZero(warpBase - warpUsed);
  const weftBalance = clampZero(weftBase - weftUsed);

  const options = (Array.isArray(podOptions) ? podOptions : []).map((option) => {
    const key = normalizeText(option && option.hambaft);
    const used = podUsed.get(key) || 0;
    const balance = clampZero(num(option && option.balance) - used);
    const available = clampZero(Math.min(balance, weftBalance));
    const selectable = option && option.selectable === false ? false : available > EPSILON;
    return { ...option, balance: round3(balance), available: round3(available), selectable };
  });

  return {
    warpBalance: round3(warpBalance),
    warpUsed: round3(warpUsed),
    weftBalance: round3(weftBalance),
    weftUsed: round3(weftUsed),
    weftShortage: round3(weftShortage),
    podOptions: options,
    rollCount: counted,
    hasSnapshot: hasSnapshotCutoff,
  };
}

/* Convenience for the entry form: one ham_pod option by hambaft text. */
export function findPodEstimate(estimate, hambaft) {
  const list = estimate && Array.isArray(estimate.podOptions) ? estimate.podOptions : [];
  const key = normalizeText(hambaft);
  return list.find((option) => normalizeText(option.hambaft) === key) || null;
}

export function isWarpEnough(estimate, weight, tarPercent) {
  const balance = clampZero(num(estimate && estimate.warpBalance));
  const needed = Math.max(0, num(weight)) * (toPercent(tarPercent) / 100);
  return balance + 0.01 >= needed;
}

export function isPodEnough(estimate, hambaft, weight, podPercent) {
  const option = findPodEstimate(estimate, hambaft);
  if (!option) return false;
  const needed = Math.max(0, num(weight)) * (toPercent(podPercent) / 100);
  return num(option.available) + 0.01 >= needed;
}

export default { estimateStock, findPodEstimate, isWarpEnough, isPodEnough };
