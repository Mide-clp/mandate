/**
 * The find labels (core/internal/labels, worker/worker/schemas: keep the three lists in step). Labels come from the core
 * already normalised; the console only orders, counts and filters them.
 */
export const LABELS = ['Meme', 'Protocol', 'Project', 'Layer 1', 'Layer 2', 'DeFi', 'AI', 'Privacy', 'RWA', 'Gaming', 'Stablecoin', 'Exchange token', 'Stock'] as const;
export type Label = (typeof LABELS)[number];

/** What each label means, for tips and the filter's title. */
export const LABEL_HELP: Record<Label, string> = {
  Meme: 'A memecoin: its value is attention and community, not a product.',
  Protocol: 'A DeFi app with value locked in it, its TVL (from DefiLlama).',
  Project: 'A project or infrastructure that builds something: code, a product, a network service.',
  'Layer 1': 'A base blockchain.',
  'Layer 2': 'A network built on top of a base blockchain.',
  DeFi: 'Decentralised finance: trading, lending, yield, derivatives.',
  AI: 'Artificial intelligence or AI agents.',
  Privacy: 'Private or anonymous payments and computation.',
  RWA: 'Real world assets brought on chain: treasuries, credit, property.',
  Gaming: 'Games and gaming platforms.',
  Stablecoin: 'A coin pegged to a currency, or its issuer.',
  'Exchange token': 'The token of an exchange.',
  Stock: "A company's shares, or a token that tracks them.",
};

/** The filter value for items with no label. */
export const NO_LABEL = 'none';

const rank = (l: string) => { const i = (LABELS as readonly string[]).indexOf(l); return i < 0 ? LABELS.length : i; };

/** Labels in chip order, unknown ones last, each once. */
export const sortLabels = (ls: readonly string[] | null | undefined): string[] => [...new Set(ls ?? [])].sort((a, b) => rank(a) - rank(b) || a.localeCompare(b));

/** Only the taxonomy's labels, in chip order: a source's raw category ("defi", "Decentralized Finance (DeFi)") is dropped. */
export const mandateLabels = (ls: readonly string[] | null | undefined): Label[] =>
  sortLabels(ls).filter((l): l is Label => (LABELS as readonly string[]).includes(l));

export type LabelCount = { label: string; n: number };

/** How many items carry each label, in chip order, plus the unlabelled count (NO_LABEL) when there are any. */
export function countLabels<T>(items: readonly T[], labelsOf: (it: T) => readonly string[] | null | undefined): LabelCount[] {
  const n = new Map<string, number>();
  let none = 0;
  for (const it of items) {
    const ls = labelsOf(it) ?? [];
    if (!ls.length) none++;
    for (const l of new Set(ls)) n.set(l, (n.get(l) ?? 0) + 1);
  }
  const out = sortLabels([...n.keys()]).map((label) => ({ label, n: n.get(label)! }));
  return none && out.length ? [...out, { label: NO_LABEL, n: none }] : out;
}

/** Whether an item passes the label filter (null lets everything through). */
export const hasLabel = (ls: readonly string[] | null | undefined, filter: string | null) =>
  filter === null || (filter === NO_LABEL ? !(ls ?? []).length : (ls ?? []).includes(filter));
