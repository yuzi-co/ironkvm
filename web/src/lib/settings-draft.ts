// A settings page holds two copies of its settings: what the server has, and
// the draft the fields edit. Its switch saves at once, with the settings as
// they were last saved, so the draft must survive that save.

// keepEdits is the draft after the switch saved: every edit stays, and only
// the keys that were just saved take the server's new value.
export function keepEdits<D extends object>(
  draft: D | null,
  saved: D,
  keys: readonly (keyof D)[]
): D {
  if (!draft) return saved;
  const next = { ...draft };
  for (const key of keys) next[key] = saved[key];
  return next;
}
