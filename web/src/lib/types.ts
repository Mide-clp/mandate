// Shapes of the core's replies that the shell and the front door read (docs/API.md). Screens of later slices add
// their own; fields the design reads that the API does not have yet are listed in the design notes.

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

/** The setup screen: every key Mandate reads, whether it is there, and the folder the files go in. */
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

export type Kill = { killed: boolean; at: string | null; by: string | null; by_service: boolean };

export type Member = { address: string; label: string; permissions: string[]; is_agent: boolean };
export type Treasury = {
  name: string;
  multisig: string;
  vault: string;
  threshold: number;
  signers: number;
  members: Member[];
  agent_address: string | null;
  agent_permissions: string[];
  agent_can_also: string[];
  read_at: string | null;
  status: string;
  warning: string | null;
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
  open_breach: { breach_id: number; run_id: number | null; suggestion_id?: number | null; proposal_id?: number | null; station: string } | null;
};
export type Lifecycle = {
  breach_id: number;
  current: string;
  exit: string | null;
  line_number: number;
  proposal_id: number | null;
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

export type LineDetail = {
  line: Line;
  readings: { at: string; check_id: number; display: string; state: string; value: number | null; sentence: string }[];
  events: { kind: string; at: string }[];
};

export type Plan = {
  id: number;
  label: string;
  sell_symbol: string;
  buy_symbol: string;
  sell_amount: number;
  sell_usd: number;
  expected_out: number;
  reading_after: number;
  restores_line: boolean;
  within_caps: boolean;
  steps: number;
  step?: number;
  sentence: string;
  kind?: string;
  pool_share?: number;
  volume_share?: number;
  price_impact_pct?: number;
  refused_reason?: string | null;
  fact_ids?: number[];
};
export type Claim = { id: number; role: string; text: string; kind: string; supports: boolean; fact_ids: number[]; status: string };
export type Attack = { id: number; claim_id: number; verdict: string; reason: string; fact_ids: number[] };
export type MemoPara = { n: number; heading: string; text: string; fact_ids: number[] };
export type Memo = { headline: string; decision: string; plan_id: number | null; paragraphs: MemoPara[]; gaps?: string[]; could_not_support?: string[] };
export type Role = { role: string; label: string; status: string; cost_usd: number; turns: number; wall_seconds: number; model: string; summary: string | null; session_id: number | null };
export type StepLive = { id: number; role: string; seq: number; tool: string; ok: boolean; refused_reason: string | null; result_excerpt: string | null; fact_ids: number[]; started_at: string; ms: number };
export type FactLite = { id: number; value: number | null; text_value: string | null; unit: string; display: string; label: string };
export type RunFull = Run & {
  line: Line | null;
  line_sentence: string;
  sentence: string;
  claims: Claim[];
  attacks: Attack[];
  memo: Memo | null;
  number_check: { ok: boolean; checked: number; unsourced: string[]; attempt: number } | null;
  score: { parts: { kind: string; points: number; max: number; why: string }[] } | null;
  score_total: number | null;
  roles: Role[];
  steps_live: StepLive[];
  facts: Record<string, FactLite>;
  lifecycle: { current: string; reached: string[]; exit: string | null } | null;
  error: string | null;
};
export type Run = {
  id: number;
  status: string;
  decision: string | null;
  stamp: string;
  cost_usd: number;
  line_number: number;
  chosen_plan_id: number | null;
  plans: Plan[];
  proposal_id: number | null;
  started_at: string;
  finished_at: string | null;
  waiting_for: unknown;
};
export type RunRow = { id: number; status: string; decision: string | null; stamp: string; line_number: number; proposal_id: number | null; started_at: string };

export type Message = { id: number; kind: string; sentence: string; link: string | null; read_at: string | null; at: string };
export type Messages = { messages: Message[]; unread: number };

export type Safety = { level: string; fact_ids: number[]; sentence: string; top10_share: number | null; mint_authority: string; freeze_authority: string };
export type Holding = {
  symbol: string;
  name: string;
  mint: string;
  amount: number;
  amount_fact: Fact | null;
  price_a: Fact | null;
  price_b: Fact | null;
  gap_pct: number | null;
  price_usd: number | null;
  value_usd: number | null;
  value_fact: Fact | null;
  share: number | null;
  stable: boolean;
  flag: 'ok' | 'one_source' | 'prices_disagree' | 'unpriced' | string;
  flag_sentence: string | null;
  safety: Safety | null;
};
export type Vault = { holdings: Holding[]; total_usd: number | null; total_fact: Fact | null; total_note: string | null; taken_at: string; slot: number; status: string; gap_limit: number };
export type Snapshot = { id: number; at: string; status: string; total_usd: number | null; holdings: { symbol: string; stable: boolean; share: number | null; value_usd: number | null }[] };

export type Proposal = { id: number; run_id: number; title: string; status: string; stamp: string; approvals: number; threshold: number; created_at: string; expires_at: string | null; sentence: string };

/** A fact as GET /api/t/{team}/facts/{id} returns it: where a figure comes from, with its parents. */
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

/** A stored answer, exactly as it arrived (GET /api/t/{team}/responses/{hash}). */
export type StoredAnswer = { hash: string; source: string; endpoint: string; status: number; fetched_at: string; bytes: number; body: unknown; pruned: boolean };

export type PlanFull = Plan & {
  kind?: 'swap' | 'transfer' | string;
  buy_symbol: string;
  expected_out_usd?: number;
  pool?: string;
  pool_share?: number;
  volume_share?: number;
  price_impact_pct?: number;
  step?: number;
  refused_reason?: string | null;
  fact_ids?: number[];
};
export type GuardCheck = { step: string; n: number; label: string; ok: boolean | null; reason: string | null; sentence: string; fact_ids: number[]; at: string | null };
/** The fix a proposal carries (GET /api/proposals/{id} "fix", from the swap merge); null for proposals before fixes. */
export type ApiFix = {
  kind: 'swap' | 'transfer';
  sell_mint: string;
  sell_symbol: string;
  sell_amount: number;
  buy_mint: string;
  buy_symbol: string;
  min_received: number | null;
  expected_out: number | null;
  sentence: string;
  price_check: { ok: boolean; sentence: string; figures?: Record<string, unknown> } | null;
  ladder: { rung: string; reason: string; steps: unknown[] } | null;
  route: unknown;
};
export type ProposalDetail = Proposal & {
  fix?: ApiFix | null;
  facts?: Record<string, FactLite>;
  reason: string;
  if_ignored: string;
  not_filed_reason: string | null;
  evidence: Fact[];
  plan: PlanFull | null;
  checks: GuardCheck[];
  events: { kind: string; actor: string; detail: Record<string, unknown>; at: string; sentence: string }[];
  squads: { multisig: string; transaction_index: number | null; squads_url: string | null; explorer_url: string | null; signature: string | null };
  lifecycle: Lifecycle | null;
  outcome: unknown;
};
export type Activity = { id: number; kind: string; ref: string; sentence: string; at: string };
