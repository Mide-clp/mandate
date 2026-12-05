/** Fills a confirm.json template; a missing slot prints n/a, never $0.00 (forms skill money-naming rule). */
import copy from './confirm.json';
export type ConfirmKey = keyof typeof copy;
type Entry = { kind: string; title: string; body: string; backOut: string; confirm: string; template?: { title?: string; body?: string; confirm?: string } };
const fill = (s: string, slots: Record<string, string | null | undefined>) => s.replace(/\{(\w+)\}/g, (_, k: string) => slots[k] ?? 'n/a');
export function confirmCopy(key: ConfirmKey, slots: Record<string, string | null | undefined> = {}) {
  const e = copy[key] as Entry;
  const t = e.template ?? {};
  return { kind: e.kind, title: fill(t.title ?? e.title, slots), body: fill(t.body ?? e.body, slots), backOut: e.backOut, confirm: fill(t.confirm ?? e.confirm, slots) };
}
