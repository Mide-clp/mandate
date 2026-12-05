<!--
  CompanyBlock: a stock's company on its asset page (GET /api/subjects/{id}/filings; docs/plan/stocks.md, S1). Who it is
  as SEC EDGAR and FMP know it: the legal name, the exchange with its MIC, the sector and industry (FMP) beside SEC's
  industry code, the fiscal year end, and the CIK with a link to its EDGAR page. Then its newest filings, newest first:
  the form in words, the date filed, the period, an 8-K's items in words, each opening the filing on sec.gov. A company
  EDGAR does not list says so in one line. Values are the core's; nothing is computed here but the words.
  Props: data (null while loading), pending, error (a sentence), onretry.
  Hooks: [data-component="CompanyBlock"], [data-company-cik], [data-filing={accession}].
-->
<script lang="ts">
  import Skeleton from '#lib/components/Skeleton.svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  import Button from '#lib/components/Button.svelte';
  import type { StockFilings, Filing } from './api';
  import { dayOnly } from './copy';
  let { data, pending = false, error, onretry }: { data: StockFilings | null; pending?: boolean; error?: string; onretry?: () => void } = $props();

  const FORMS: Record<string, string> = {
    '10-K': 'Annual report', '10-K/A': 'Annual report, amended', '10-Q': 'Quarterly report', '10-Q/A': 'Quarterly report, amended',
    '8-K': 'Current report', '8-K/A': 'Current report, amended', '4': 'Insider trade', 'DEF 14A': 'Proxy statement',
    'SC 13D': 'Active holder over 5%', 'SC 13D/A': 'Active holder over 5%, amended', 'SC 13G': 'Passive holder over 5%',
    'SC 13G/A': 'Passive holder over 5%, amended', 'SCHEDULE 13D': 'Active holder over 5%', 'SCHEDULE 13G': 'Passive holder over 5%',
    'SCHEDULE 13D/A': 'Active holder over 5%, amended', 'SCHEDULE 13G/A': 'Passive holder over 5%, amended', 'S-1': 'Registration',
    'S-3': 'Shelf registration', '424B4': 'Prospectus', '20-F': 'Annual report (foreign issuer)', '6-K': 'Report (foreign issuer)', '40-F': 'Annual report (Canada)',
  };
  const ITEMS: Record<string, string> = {
    '1.01': 'agreement', '1.02': 'agreement ended', '1.05': 'cybersecurity incident', '2.01': 'acquisition or sale', '2.02': 'results',
    '2.03': 'new debt', '2.05': 'restructuring', '2.06': 'impairment', '3.01': 'listing notice', '4.01': 'auditor change',
    '4.02': 'past results unreliable', '5.02': 'officer or director change', '5.07': 'shareholder vote', '7.01': 'disclosure', '8.01': 'other events',
  };
  const formWord = (f: Filing) => FORMS[f.form.toUpperCase()] ?? f.form;
  const itemWords = (f: Filing) => (f.items ?? '').split(',').map((x) => x.trim()).filter((x) => x && x !== '9.01').map((x) => ITEMS[x] ?? `item ${x}`);
  const fye = $derived.by(() => {
    const v = (data?.fiscal_year_end ?? '').replace('-', '');
    if (v.length !== 4) return '';
    const m = Number(v.slice(0, 2)), d = Number(v.slice(2));
    const M = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'][m - 1];
    return M ? `${d} ${M}` : '';
  });
  const exchange = $derived(data ? [data.exchange, data.mic && data.mic !== data.exchange ? data.mic : ''].filter(Boolean).join(' · ') : '');
  const sector = $derived(data ? [data.sector, data.industry].filter(Boolean).join(', ') : '');
  const safe = (u: string | undefined) => (u && /^https:\/\/www\.sec\.gov\//.test(u) ? u : null);
</script>

<div class="co" data-component="CompanyBlock">
  {#if pending && !data}
    <Skeleton lines={4} />
  {:else if error && !data}
    <p class="t-secondary muted">{error}</p>
    {#if onretry}<div><Button variant="ghost" size="sm" glyph="rotate-cw" onclick={onretry}>Retry</Button></div>{/if}
  {:else if data}
    {#if data.legal_name}<p class="t-body lead">{data.legal_name}</p>{/if}
    <dl class="facts">
      <div><dt class="t-caption">Exchange</dt><dd class="t-secondary">{exchange || 'Not resolved yet'}</dd></div>
      <div><dt class="t-caption">Sector</dt><dd class="t-secondary">{sector || 'Not known yet'}</dd></div>
      {#if data.sic_description}<div><dt class="t-caption">SEC industry</dt><dd class="t-secondary">{data.sic_description}{data.sic ? ` (SIC ${data.sic})` : ''}</dd></div>{/if}
      {#if fye}<div><dt class="t-caption">Fiscal year ends</dt><dd class="t-secondary">{fye}</dd></div>{/if}
      <div><dt class="t-caption">SEC CIK</dt><dd class="t-secondary" data-company-cik>
        {#if data.cik && safe(data.edgar_url)}<a class="link" href={safe(data.edgar_url)} target="_blank" rel="noopener noreferrer">{data.cik} on EDGAR<span class="sr-only"> (opens in new tab)</span></a>
        {:else}Not found on EDGAR{/if}
      </dd></div>
    </dl>
    {#if data.error}<p class="t-caption muted">{data.error}</p>{/if}
    {#if data.filings.length}
      <h3 class="t-label sub">Latest filings</h3>
      <ol class="filings">
        {#each data.filings as f (f.accession + f.url)}
          <li data-filing={f.accession}>
            <span class="form t-data">{f.form}</span>
            <span class="what">
              {#if safe(f.url)}<a class="link" href={safe(f.url)} target="_blank" rel="noopener noreferrer">{formWord(f)}<span class="sr-only"> (opens in new tab)</span></a>{:else}{formWord(f)}{/if}
              {#if itemWords(f).length}<span class="t-caption items">{itemWords(f).join(', ')}</span>{/if}
            </span>
            <span class="t-caption when" data-mask>{dayOnly(f.filed)}{f.report_date && f.report_date !== f.filed ? `, for ${dayOnly(f.report_date)}` : ''}</span>
          </li>
        {/each}
      </ol>
    {:else if !data.error}
      <p class="t-caption muted"><Glyph name="file-text" /> No filings listed yet.</p>
    {/if}
  {/if}
</div>

<style>
  .co { display: grid; gap: var(--size-3); }
  .lead { margin: 0; font-weight: 500; }
  .muted { margin: 0; color: var(--fg-muted); }
  .facts { display: grid; gap: var(--size-1); margin: 0; }
  .facts div { display: grid; grid-template-columns: 128px minmax(0, 1fr); gap: var(--size-3); align-items: baseline; }
  .facts dt { color: var(--fg-muted); }
  .facts dd { margin: 0; overflow-wrap: anywhere; }
  .sub { margin: var(--size-2) 0 0; color: var(--fg-muted); }
  .filings { display: grid; margin: 0; padding: 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .filings li { display: grid; grid-template-columns: 72px minmax(0, 1fr) auto; gap: var(--size-3); align-items: baseline; padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .form { font-weight: 500; }
  .what { display: grid; gap: 2px; min-width: 0; }
  .items, .when { color: var(--fg-muted); }
  .link { color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; }
  .link:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  @media (width < 640px) {
    .facts div { grid-template-columns: 1fr; gap: 0; }
    .filings li { grid-template-columns: 56px minmax(0, 1fr); }
    .when { grid-column: 2; }
  }
</style>
