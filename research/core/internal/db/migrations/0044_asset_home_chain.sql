-- Where each crypto asset lives: its home chain and address.
--
-- The mint resolver (core/internal/tokens) keeps the
-- Solana address CoinGecko lists for a coin, and the identity block made
-- any confirmed mint the coin's address on Solana. CoinGecko lists bridged
-- copies on Solana for many coins issued elsewhere (BAT and INJ are
-- Ethereum tokens), so those read "Mint address, Solana". The fix in code
-- reads CoinGecko's home platform (asset_platform_id) and shows a Solana
-- mint as the address only when Solana is where the asset is issued. This
-- migration adds where that answer is kept and corrects what can be
-- corrected without a guess:
--
--   subject_tokens.home_chain       the chain the coin, or a protocol's
--                                   token, is issued on (a CoinGecko
--                                   platform id, or a layer 1's own chain)
--   subject_tokens.home_address     its contract or mint there; null for a
--                                   layer 1 coin
--   subject_tokens.native           true for a layer 1's own coin, false
--                                   for a token with a home platform, null
--                                   while not known
--   subject_tokens.home_source      how it is known, in words
--   subject_tokens.platforms        CoinGecko's platforms map as read
--   subject_tokens.home_checked_at  when the resolver last read it; a coin
--                                   or protocol with a CoinGecko id and no
--                                   answer yet is due for the resolver
--   chain_fixes_0044                every subjects.chain this migration
--                                   wrote, with the value before, for the
--                                   rollback
--
-- Corrections, each only where it is certain:
--
--   1. A token (or memecoin) with no chain whose identifier is a base58
--      address of 32 to 44 characters is a Solana mint: chain = 'solana'.
--      A TRON address (T and 33 more) has the same alphabet and is left
--      alone. Skipped when another subject already holds that identity
--      (subjects_identity is unique on kind, chain, identifier, name).
--   2. A coin whose CoinGecko id is a layer 1's own coin (the list below,
--      the same as identity.NativeCoins in Go) is native, on that chain.
--
-- Nothing else is guessed: a 0x address with no chain needs a lookup (the
-- resolver asks DexScreener and keeps a chain only when every pool is on
-- one chain), and a coin's home platform needs CoinGecko; until then the
-- console says "Chain not known".
--
-- Only attributes change. No subject id changes, so research, theses,
-- positions, watchlist rows and dedupe keys keyed by subject id stay as
-- they are; no row is deleted.
--
-- Re-runnable: columns and the table are created if missing, each update
-- touches only rows still unset, and chain_fixes_0044 keeps the first value
-- it saw.
--
-- Rollback:
--   update subjects s set chain = f.old_chain, updated_at = now()
--     from chain_fixes_0044 f where f.subject_id = s.id;
--   drop table if exists chain_fixes_0044;
--   alter table subject_tokens drop column if exists home_chain,
--     drop column if exists home_address, drop column if exists native,
--     drop column if exists home_source, drop column if exists platforms,
--     drop column if exists home_checked_at;
--   and put back the identity, tokens and prices code of this change.

alter table subject_tokens add column if not exists home_chain text;
alter table subject_tokens add column if not exists home_address text;
alter table subject_tokens add column if not exists native boolean;
alter table subject_tokens add column if not exists home_source text;
alter table subject_tokens add column if not exists platforms jsonb;
alter table subject_tokens add column if not exists home_checked_at timestamptz;

create table if not exists chain_fixes_0044 (
    subject_id uuid primary key references subjects(id) on delete cascade,
    old_chain  text,
    new_chain  text not null,
    fixed_at   timestamptz not null default now()
);

-- 1. A base58 mint with no chain is a Solana token.
with fix as (
    select s.id, s.chain as old_chain
    from subjects s
    where s.kind in ('token', 'memecoin')
      and nullif(btrim(coalesce(s.chain, '')), '') is null
      and s.identifier ~ '^[1-9A-HJ-NP-Za-km-z]{32,44}$'
      and s.identifier !~ '^T[1-9A-HJ-NP-Za-km-z]{33}$'
      and not exists (
          select 1 from subjects o
          where o.id <> s.id and o.kind = s.kind and coalesce(o.chain, '') = 'solana'
            and coalesce(o.identifier, '') = coalesce(s.identifier, '') and coalesce(o.name, '') = coalesce(s.name, ''))
), logged as (
    insert into chain_fixes_0044 (subject_id, old_chain, new_chain)
    select id, old_chain, 'solana' from fix
    on conflict (subject_id) do nothing
)
update subjects s set chain = 'solana', updated_at = now()
from fix where fix.id = s.id;

-- 2. Layer 1 coins are native. Keep this list equal to identity.NativeCoins.
with native(cg, chain) as (values
    ('bitcoin', 'bitcoin'), ('ethereum', 'ethereum'), ('solana', 'solana'), ('near', 'near'),
    ('sui', 'sui'), ('avalanche-2', 'avalanche'), ('celestia', 'celestia'), ('kaia', 'kaia'),
    ('the-open-network', 'ton'), ('aptos', 'aptos'), ('cardano', 'cardano'), ('polkadot', 'polkadot'),
    ('cosmos', 'cosmos'), ('tron', 'tron'), ('binancecoin', 'bsc'), ('litecoin', 'litecoin'),
    ('dogecoin', 'dogecoin'), ('ripple', 'xrp'), ('stellar', 'stellar'), ('monero', 'monero'),
    ('zcash', 'zcash'), ('bitcoin-cash', 'bitcoin-cash'), ('algorand', 'algorand'),
    ('hedera-hashgraph', 'hedera'), ('tezos', 'tezos'), ('kaspa', 'kaspa'), ('hyperliquid', 'hyperliquid')
)
update subject_tokens t
set native = true, home_chain = n.chain, home_address = null, home_source = 'a layer 1 coin, with no contract'
from subjects s, native n
where s.id = t.subject_id and s.kind = 'coin'
  and lower(coalesce(t.coingecko_id, s.identifier)) = n.cg
  and t.native is null and t.home_chain is null;
