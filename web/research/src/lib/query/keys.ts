/**
 * Query key factories (stack skill). The first segment equals the SSE `entity` string so the bridge can patch
 * [entity, entity_id]; a key named anything else is a screen that never updates. Shapes: [entity] for lists,
 * [entity, id] for one record, [entity, 'list', filters] for filtered lists.
 */
const entity = <N extends string>(name: N) => ({
  all: () => [name] as const,
  one: (id: string) => [name, id] as const,
  list: (filters: Record<string, unknown> = {}) => [name, 'list', filters] as const,
});
export const keys = {
  subject: entity('subject'), candidate: entity('candidate'), bundle: entity('bundle'), run: entity('run'), job: entity('job'),
  report: entity('report'), provider: entity('provider'), settings: entity('settings'), evidence: entity('evidence'),
  snapshots: entity('snapshots'), picks: entity('picks'), feeds: entity('feeds'), spend: entity('spend'), portfolio: entity('portfolio'),
  gate_thresholds: entity('gate_thresholds'), needs_you: entity('needs_you'), read_marker: entity('read_marker'), tape: entity('tape'),
  watchlist: entity('watchlist'), notifications: entity('notifications'),
  digest: { all: () => ['digest'] as const, since: (since: string | null) => ['digest', { since }] as const },
  search: { q: (q: string) => ['search', q] as const },
};
