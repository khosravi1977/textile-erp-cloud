/* Exponential backoff with jitter.
 * delay(attempt) = min(300s, 5s * 2^(attempt-1)) * (0.75 .. 1.25), capped at 5 min. */

export const BACKOFF_BASE_MS = 5000;
export const BACKOFF_CAP_MS = 300000;
export const JITTER_MIN = 0.75;
export const JITTER_MAX = 1.25;

export function normalizeAttempt(attempt) {
  const num = Number(attempt);
  if (!Number.isFinite(num) || num < 1) return 1;
  return Math.min(64, Math.floor(num));
}

export function baseDelay(attempt) {
  const level = normalizeAttempt(attempt) - 1;
  const raw = BACKOFF_BASE_MS * 2 ** Math.min(level, 16);
  return Math.min(BACKOFF_CAP_MS, raw);
}

/* `random` is injectable for tests; must return [0, 1). */
export function backoffDelay(attempt, random = Math.random) {
  const base = baseDelay(attempt);
  const sample = typeof random === 'function' ? Number(random()) : 0.5;
  const clamped = Math.min(1, Math.max(0, Number.isFinite(sample) ? sample : 0.5));
  const jitter = JITTER_MIN + clamped * (JITTER_MAX - JITTER_MIN);
  return Math.min(BACKOFF_CAP_MS, Math.round(base * jitter));
}

export function backoffUntil(attempt, now = Date.now(), random = Math.random) {
  return Number(now) + backoffDelay(attempt, random);
}

export function isBackingOff(backoffUntilMs, now = Date.now()) {
  const until = Number(backoffUntilMs);
  return Number.isFinite(until) && until > Number(now);
}

/* Manual sync bypasses the wait; automatic triggers respect it. */
export function shouldWaitForBackoff(backoffUntilMs, reason, now = Date.now()) {
  if (reason === 'manual') return false;
  return isBackingOff(backoffUntilMs, now);
}

export function nextAttempt(previous) {
  const num = Number(previous);
  if (!Number.isFinite(num) || num < 0) return 1;
  return Math.min(64, Math.floor(num) + 1);
}

export default {
  BACKOFF_BASE_MS,
  BACKOFF_CAP_MS,
  baseDelay,
  backoffDelay,
  backoffUntil,
  isBackingOff,
  shouldWaitForBackoff,
  nextAttempt,
};
