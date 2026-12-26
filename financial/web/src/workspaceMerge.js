// Three-way merge for the financial workspace document.
//
// The workspace is one JSON document saved with optimistic concurrency
// (revision CAS). When the server reports a conflict (409) or the poller
// adopts a newer revision while local edits exist, we merge three states:
//   base   — the last state both sides agreed on (baseDocRef)
//   server — the fresh state from the server
//   local  — the user's working copy
//
// Rules per top-level key:
//   arrays — merged per row (see mergeRows below)
//   other  — local wins if it moved away from base, otherwise server wins
//
// Row merge rules (row identity via workspaceRowKey):
//   row in local and local differs from base  -> local wins (user edit)
//   row in local and identical to base         -> server wins
//   row missing from local (user deleted it)   -> dropped unless the server
//                                                 changed it since base
//   row only in local                          -> kept (user addition)

function workspaceRowKey(row) {
  const r = row && typeof row === 'object' ? row : {};
  const id = r.id ?? r.number ?? r.sourceId ?? r.checkNo ?? r.trackingNo;
  return id !== undefined && String(id).trim() !== '' ? String(id) : 'json:' + JSON.stringify(r);
}

function rowEquals(left, right) {
  return JSON.stringify(left) === JSON.stringify(right);
}

function mergeRows(baseRows, serverRows, localRows) {
  const baseMap = new Map(baseRows.map(r => [workspaceRowKey(r), r]));
  const localMap = new Map(localRows.map(r => [workspaceRowKey(r), r]));
  const seen = new Set();
  const merged = [];
  serverRows.forEach(r => {
    const k = workspaceRowKey(r);
    seen.add(k);
    const lr = localMap.get(k);
    if (lr !== undefined) {
      merged.push(rowEquals(lr, baseMap.get(k)) ? r : lr);
      return;
    }
    // Deleted locally: the deletion sticks only while the server row is
    // unchanged since base; a server-side edit keeps the row visible so the
    // user can re-decide instead of silently losing either side.
    if (!rowEquals(r, baseMap.get(k))) merged.push(r);
  });
  localRows.forEach(r => {
    const k = workspaceRowKey(r);
    if (seen.has(k)) return;
    // Server-deleted rows stand unless the user touched them locally.
    if (baseMap.has(k) && rowEquals(r, baseMap.get(k))) return;
    merged.push(r);
  });
  return merged;
}

function mergeWorkspace3Way(base, server, local) {
  const out = { ...(server || {}) };
  const keys = new Set([...Object.keys(local || {}), ...Object.keys(server || {})]);
  keys.forEach(key => {
    const lv = local ? local[key] : undefined;
    const sv = server ? server[key] : undefined;
    const bv = base ? base[key] : undefined;
    if (Array.isArray(lv) || Array.isArray(sv)) {
      out[key] = mergeRows(
        Array.isArray(bv) ? bv : [],
        Array.isArray(sv) ? sv : [],
        Array.isArray(lv) ? lv : [],
      );
      return;
    }
    if (JSON.stringify(lv) !== JSON.stringify(bv)) { out[key] = lv; return; }
    if (JSON.stringify(sv) !== JSON.stringify(bv)) { out[key] = sv; return; }
    out[key] = lv !== undefined ? lv : sv;
  });
  return out;
}

export { mergeWorkspace3Way, workspaceRowKey };
