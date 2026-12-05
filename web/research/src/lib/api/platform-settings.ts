/** The platform settings service for app segments (TECHNICAL 9.4, decision D14): an app's segment schema, its values,
 *  plain key writes, versioned rule sets and the confirm token a raise needs. The research segment keeps its own routes
 *  (#lib/api/settings); these serve the segments of the other apps (today Meme Desk, app "meme"). */
import { apiFetch } from './fetch';

/** mode_switch (D32, MW): an app's paper or live switch; saving runs the app's own switch, never a settings write. */
export type SegmentFieldType = 'boolean' | 'number' | 'integer' | 'choice' | 'text' | 'json' | 'chat_list' | 'mode_switch';
export type SegmentField = {
  key: string; label: string; help?: string; type: SegmentFieldType; unit?: string; min?: number; max?: number; step?: number;
  options?: { value: string; label: string }[]; confirm?: string;
  /** The value the app reads when the row is missing (the segment marks a value changed from it). */
  default?: unknown;
  /** A boolean whose off needs saying first (a stop rule): the dialog the segment opens before writing false. */
  off_confirm?: { title: string; body: string; confirm?: string; back_out?: string };
};
export type SegmentGroup = { id: string; title: string; note?: string; fields: SegmentField[] };
/** A section of the segment, by what the operator is doing: whole groups, single keys through parts, and the rails. */
export type SegmentSectionSpec = { id: string; title: string; note: string; versioned?: boolean; groups?: string[]; parts?: { title: string; note?: string; keys: string[] }[] };
export type SegmentSchema = {
  app: string; title: string; groups: SegmentGroup[]; versioned?: { key: string; label: string; note?: string; fields: SegmentField[] };
  sections?: SegmentSectionSpec[];
};

/** One block inside a section: a schema group (less the keys a part took) or a part naming single keys. */
export type SectionBlock = { kind: 'group' | 'part'; id: string; title: string; note?: string; fields: SegmentField[] };
export type SegmentSection = { id: string; title: string; note: string; versioned: boolean; blocks: SectionBlock[] };

/**
 * The segment's sections, each key in exactly one: a key a part names goes there, any other key goes with its group,
 * and a key no section claims lands in a closing "More settings" section, so a new key always shows. A schema with no
 * sections reads as one section per group, with the rails first.
 */
export function sectionsOf(schema: SegmentSchema): SegmentSection[] {
  const specs: SegmentSectionSpec[] = schema.sections?.length
    ? schema.sections
    : [...(schema.versioned ? [{ id: 'limits', title: schema.versioned.label, note: schema.versioned.note ?? '', versioned: true }] : []),
      ...schema.groups.map((g) => ({ id: g.id, title: g.title, note: g.note ?? '', groups: [g.id] }))];
  const fieldOf = new Map(schema.groups.flatMap((g) => g.fields.map((f) => [f.key, f] as const)));
  const byPart = new Set(specs.flatMap((s) => (s.parts ?? []).flatMap((p) => p.keys)));
  const placed = new Set<string>();
  const out: SegmentSection[] = specs.map((s) => {
    const blocks: SectionBlock[] = [];
    for (const gid of s.groups ?? []) {
      const g = schema.groups.find((x) => x.id === gid);
      if (!g) continue;
      const fields = g.fields.filter((f) => !byPart.has(f.key) && !placed.has(f.key));
      fields.forEach((f) => placed.add(f.key));
      if (fields.length) blocks.push({ kind: 'group', id: g.id, title: g.title, note: g.note, fields });
    }
    (s.parts ?? []).forEach((p, i) => {
      const fields = p.keys.map((k) => fieldOf.get(k)).filter((f): f is SegmentField => !!f && !placed.has(f.key));
      fields.forEach((f) => placed.add(f.key));
      if (fields.length) blocks.push({ kind: 'part', id: `${s.id}-${i + 1}`, title: p.title, note: p.note, fields });
    });
    return { id: s.id, title: s.title, note: s.note, versioned: Boolean(s.versioned && schema.versioned), blocks };
  });
  if (schema.versioned && !out.some((s) => s.versioned)) out.unshift({ id: 'limits', title: schema.versioned.label, note: schema.versioned.note ?? '', versioned: true, blocks: [] });
  const rest = schema.groups.map((g) => ({ ...g, fields: g.fields.filter((f) => !placed.has(f.key)) })).filter((g) => g.fields.length);
  if (rest.length) out.push({ id: 'more', title: 'More settings', note: 'Settings no section names yet.', versioned: false, blocks: rest.map((g) => ({ kind: 'group' as const, id: g.id, title: g.title, note: g.note, fields: g.fields })) });
  return out.filter((s) => s.versioned || s.blocks.length);
}

/** Whether a saved value differs from the field's default (JSON equal, key order ignored); false when there is no default. */
export function changedFromDefault(f: SegmentField, value: unknown): boolean {
  if (!('default' in f) || value === undefined) return false;
  const canon = (v: unknown): unknown => (Array.isArray(v) ? v.map(canon) : v && typeof v === 'object' ? Object.fromEntries(Object.entries(v as Record<string, unknown>).sort(([a], [b]) => (a < b ? -1 : 1)).map(([k, x]) => [k, canon(x)])) : v);
  return JSON.stringify(canon(value ?? null)) !== JSON.stringify(canon(f.default ?? null));
}

export type RuleSetVersion = { version: number; created_at: string; author: string; note: string | null; active: boolean };
export type SegmentValues = {
  app: string;
  values: Record<string, unknown>;
  updated: Record<string, { at: string; by: string | null }>;
  versioned: { key: string; active: { version: number; value: Record<string, unknown>; created_at: string; author: string; note: string | null } | null; versions: RuleSetVersion[] } | null;
};
export type ConfirmToken = { action: string; token: string; expires_at: string; title: string; body: string; confirm: string; back_out: string };

const q = (app: string) => `?app=${encodeURIComponent(app)}`;
export const getSegmentSchema = (app: string) => apiFetch<SegmentSchema>(`/api/platform/settings/schema${q(app)}`);
export const getSegmentValues = (app: string) => apiFetch<SegmentValues>(`/api/platform/settings${q(app)}`);

/** The confirm token for a raise: bound to the key and the exact value, sent back as X-Confirm-Token on the write. */
export const getRaiseToken = (action: string, key: string, value: unknown) =>
  apiFetch<ConfirmToken>(`/api/confirm/${encodeURIComponent(action)}?key=${encodeURIComponent(key)}&value=${encodeURIComponent(JSON.stringify(value))}`);

const confirmHeader = (token?: string): Record<string, string> => (token ? { 'X-Confirm-Token': token } : {});
export const putSegmentKey = (key: string, value: unknown, token?: string, note?: string) =>
  apiFetch<{ key: string; value: unknown; previous: unknown }>(`/api/platform/settings/${encodeURIComponent(key)}`, { method: 'PUT', body: note ? { value, note } : { value }, headers: confirmHeader(token) });
export const postRuleSet = (key: string, value: Record<string, unknown>, note: string, token?: string) =>
  apiFetch<{ version: number; value: Record<string, unknown>; created_at: string; author: string; note: string | null; active: boolean }>(
    `/api/platform/settings/${encodeURIComponent(key)}`, { method: 'POST', body: { value, note }, headers: confirmHeader(token) });

/** A raise: a number above the current one, or a switch turned on. Only fields marked confirm ever need the token. */
export function raises(f: SegmentField, from: unknown, to: unknown): boolean {
  if (!f.confirm) return false;
  if (f.type === 'boolean') return !from && Boolean(to);
  if (f.type === 'number' || f.type === 'integer') return typeof to === 'number' && (typeof from !== 'number' || to > from);
  return false;
}

/** A dotted field key ("breakers.loss_streak") read from and written into a rule set value. */
export function readPath(v: Record<string, unknown> | null | undefined, path: string): unknown {
  let cur: unknown = v;
  for (const part of path.split('.')) {
    if (cur === null || typeof cur !== 'object') return undefined;
    cur = (cur as Record<string, unknown>)[part];
  }
  return cur;
}
export function writePath(v: Record<string, unknown>, path: string, value: unknown): void {
  const parts = path.split('.');
  let cur = v;
  for (const part of parts.slice(0, -1)) {
    if (cur[part] === null || typeof cur[part] !== 'object') cur[part] = {};
    cur = cur[part] as Record<string, unknown>;
  }
  cur[parts[parts.length - 1]] = value;
}
