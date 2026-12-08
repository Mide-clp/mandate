// Shapes of the core's replies that the shell and the front door read. Other screens add their own shapes.

export type Mode = {
  /** setup: keys are missing, and every page shows the setup screen. */
  mode: 'setup' | 'watch_only' | 'watch_and_memo' | 'live';
  reason: string;
  killed: boolean;
  check_minutes: number;
  signed_in: boolean;
  network: string;
  setup?: SetupMode | null;
};

/** The setup screen: each key that Mandate reads, if it is present, and the folder for the files. */
export type SetupMode = {
  keys: { file: string; name: string; does: string; what: string; optional: boolean; state: 'added' | 'missing' | 'bad' }[];
  where: string;
  checked_at: string;
};

export type TeamRef = { id: number; name: string };

export type Me = {
  signed_in: boolean;
  subject: string | null;
  role: 'user' | 'admin' | null;
  teams: TeamRef[];
  team: TeamRef | null;
  access: 'viewer' | 'member' | 'admin';
};

export type Member = { address: string; label: string; permissions: string[] };
export type Treasury = {
  name: string;
  multisig: string;
  vault: string;
  threshold: number;
  signers: number;
  members: Member[];
  read_at: string | null;
  status: string;
};

export type Fact = { id: number; value: number | null; text_value: string | null; unit: string; display: string; label: string };

export type Gauge = { breached: boolean; max: number; min: number; threshold: number; threshold_label: string; value: number | null; kind?: 'at_most' | 'at_least' | 'limit' };
export type Line = {
  id: number;
  line_id: string;
  number: number;
  metric: string;
  name?: string;
  since?: string | null;
  checked_at?: string | null;
  series?: (number | null)[];
  min_hours?: number;
  params?: Record<string, unknown>;
  op: 'gte' | 'lte' | 'gt' | 'lt' | 'eq';
  threshold: number;
  unit: string;
  severity: string;
  state: 'holding' | 'tripping' | 'breached' | 'unknown' | string;
  sentence: string;
  consecutive_checks: number;
  trip_count: number;
  gauge: Gauge;
  reading: { at: string; display: string; fact: Fact | null; reason: string | null; sentence: string; value: number | null } | null;
  open_breach: { breach_id: number; run_id: number | null; suggestion_id: number | null; station: string } | null;
  /** A rule outside its limit: its own open suggestion, or the core's sentence on why there is none. */
  suggestion_id?: number | null;
  no_suggestion?: string | null;
};
export type Lifecycle = {
  breach_id: number;
  current: string;
  exit: string | null;
  line_number: number;
  suggestion_id: number | null;
  reached: string[];
  run_id: number | null;
};
export type Policy = {
  in_force_since: string | null;
  series_to?: string | null;
  next_check_at?: string | null;
  monthly_burn_usd?: number | null;
  stable_mints?: string[];
  version?: number | null;
  last_check: { at: string; id: number; status: string; trigger: string } | null;
  lifecycle: Lifecycle | null;
  lines: Line[];
  /** The hourly check is paused for this team. */
  watch_paused?: boolean;
  vault_total_usd?: number | null;
};

/** A fact from GET /api/t/{team}/facts/{id}: the source of a figure, with its parents. */
export type FactFull = {
  id: number;
  name: string;
  label: string;
  subject_label: string;
  value: number | null;
  text_value: string | null;
  unit: string;
  display: string;
  as_of: string;
  source: 'coingecko' | 'solana_rpc' | 'jupiter' | 'derived' | 'declared' | string;
  endpoint: string | null;
  fetched_at: string | null;
  response_hash: string | null;
  json_path: string | null;
  formula: string | null;
  worked: string | null;
  parents: FactFull[];
  slot: number | null;
};

/** A stored answer, unchanged from its source (GET /api/t/{team}/responses/{hash}). */
export type StoredAnswer = { hash: string; source: string; endpoint: string; status: number; fetched_at: string; bytes: number; body: unknown; pruned: boolean };
