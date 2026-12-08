/** Key labels for the platform: the modifier prints as the command glyph on macOS and Ctrl on other systems. Detected one time. */
const nav = typeof navigator === 'undefined' ? null : navigator;
const platform = ((nav as unknown as { userAgentData?: { platform?: string } })?.userAgentData?.platform ?? nav?.platform ?? '').toLowerCase();
export const isMac = /mac|iphone|ipad|ipod/.test(platform);
export const MOD = isMac ? '⌘' : 'Ctrl';

/** "mod+k" to "⌘K" or "Ctrl K". Single letters to uppercase. "esc" to "Esc". "enter" to "Enter". */
export function keyLabel(key: string): string {
  const k = key.trim().toLowerCase();
  if (k === 'esc' || k === 'escape') return 'Esc';
  if (k === 'enter') return 'Enter';
  if (k === 'space') return 'Space';
  if (k.startsWith('mod+')) return isMac ? `${MOD}${k.slice(4).toUpperCase()}` : `${MOD} ${k.slice(4).toUpperCase()}`;
  return k.length === 1 ? k.toUpperCase() : key;
}

/** A chord "g h" becomes ["G", "H"]. A combo "mod+k" stays one label. */
export function keyParts(keys: string): string[] {
  return keys.includes(' ') ? keys.split(' ').map(keyLabel) : [keyLabel(keys)];
}
