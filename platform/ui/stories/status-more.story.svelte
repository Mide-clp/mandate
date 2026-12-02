<script lang="ts" module>
  export const meta = { title: 'Times, addresses, chains, labels, costs', group: 'Status' };
</script>
<script lang="ts">
  import { RelativeTime, AddressRow, ChainTag, LabelChips, CostTip, BlockHead, type AssetPlace } from '../src';
  const now = Date.now();
  const iso = (ms: number) => new Date(now - ms).toISOString();
  const mint: AssetPlace = { chain: 'solana', label: 'Solana', known: true, address: 'EFGH1111111111111111111111111111111111p2q', address_kind: 'mint', explorer: { kind: 'solscan', label: 'Solscan', url: 'https://solscan.io/token/EFGH1111111111111111111111111111111111p2q' } };
  const unknown: AssetPlace = { label: 'Chain not known', known: false };
</script>

<BlockHead label="RelativeTime" meta="exact instant in the tip" />
<p class="t-body row">Reviewed <RelativeTime at={iso(9_000)} />, entered <RelativeTime at={iso(3_840_000)} prefix="at" />, first seen <RelativeTime at={iso(3 * 86_400_000)} compact />, next <RelativeTime at={new Date(now + 161_000).toISOString()} /></p>
<BlockHead label="AddressRow and ChainTag" />
<AddressRow place={mint} name="WOOF" />
<p class="t-body row"><ChainTag place={mint} address /> <ChainTag place={unknown} /></p>
<BlockHead label="LabelChips" />
<LabelChips labels={['Curve', 'Control group', 'Migrated', 'Bundle wallets', 'Tracked wallet']} order={['Control group', 'Curve', 'Migrated']} help={{ 'Control group': 'Traded at random to measure the screen.' }} max={3} />
<BlockHead label="CostTip" />
<p class="t-body row">This review cost <CostTip cost={{ cost_usd: '0.03140000', calls: 3, scope: 'UTC day today', price_table_versions: ['v4'] }} />; unpriced: <CostTip cost={null} /></p>

<style>
  .row { display: flex; flex-wrap: wrap; gap: var(--size-3); align-items: baseline; margin: var(--size-3) 0 var(--size-8); }
</style>
