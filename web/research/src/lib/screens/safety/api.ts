/**
 * The token safety check (core/internal/safety): GET /api/portfolio/assets/{subject}/safety. Read only, cached by the
 * core for 15 minutes; ?refresh=1 asks again (the core still answers from its cache inside a minute). Sources are
 * key-free labels; nothing here ever carries a credential.
 */
import { api } from '#lib/api';

export type SafetyLevel = 'ok' | 'watch' | 'risk' | 'unknown';
export type SafetyCheck = { key: string; level: SafetyLevel; value: unknown; limit?: number };
export type SafetyReport = {
  subject_id: string; ticker: string; kind: string; chain: string; address: string; applicable: boolean; reason?: string;
  level: SafetyLevel; checked_at: string; cached: boolean;
  mint: { mint_authority: string | null; freeze_authority: string | null; program: string; extensions: string[]; dangerous_extensions: string[]; supply: string; decimals: number } | null;
  holders: { count: number; at_least: boolean } | null;
  top10_share: number | null;
  market: { price_usd: number; liquidity_usd: number; volume_24h_usd: number; market_cap_usd: number; fdv_usd: number; dex: string; pair_url: string; pair_created_at: string | null; pairs: number } | null;
  checks: SafetyCheck[]; links: { label: string; url: string }[]; sources: string[]; errors?: Record<string, string>;
};

export const getSafety = (subject: string, refresh = false) =>
  api.get<SafetyReport>(`/api/portfolio/assets/${encodeURIComponent(subject)}/safety${refresh ? '?refresh=1' : ''}`);
