<!-- S14 How it works, slim (operator decision 5, 4 Dec 2026; HANDOFF 4 and 5 Dec rows "How it works", "How it works
     and Activity (plain words)" and "How it works, Glossary"). One page, no drawing: how a note is written and checked
     (Look, Call and conditions, The doubter, Checked and fingerprinted, Checked every day), the watch set (the rule
     and the list from GET /api/watchset, linking to the rule on the Record), what the check-up looks at, the five
     stages after Check this every hour, what Mandate never does without you, for your team (controls and costs),
     where the data comes from, and All terms (the glossary from help.ts as helpVoice.ts changes it). Cadences,
     allowances and dates come from GET /api/guide, never typed here. Visitors see it without the sidebar. -->
<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { page } from '$app/state';
  import { app } from '$lib/state/app.svelte';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import Help from '$lib/ui/Help.svelte';
  import { longDay, usd } from '$lib/format';
  import { helpSetup } from '$lib/helpFor';
  import { GLOSSARY_REPLACED } from '$lib/helpVoice';
  import { slugOf } from '@platform/ui/context/glossary.svelte';
  import { getWatchset, type Watchset } from '$lib/record';
  import { getGuide, every, hourUTC, type GuideFacts } from '$lib/activity';

  let g = $state<GuideFacts | null>(null);
  let ws = $state<Watchset | null>(null);
  getGuide().then((x) => (g = x), () => (g = null));
  getWatchset().then((x) => (ws = x), () => (ws = null));

  const terms = helpSetup().glossary;
  // a help mark still names some terms by their designer's names ("Signing setup"): those land on the renamed entry
  const oldSlugs = new Map<string, string[]>();
  for (const [old, r] of Object.entries(GLOSSARY_REPLACED)) {
    if (r && slugOf(r.term) !== slugOf(old)) oldSlugs.set(r.term, [...(oldSlugs.get(r.term) ?? []), slugOf(old)]);
  }
  const teamId = $derived(app.me?.team?.id ?? app.demoId);
  const own = $derived(!!app.me?.team && !app.me.team.is_demo);

  const day0 = (d: string) => longDay(d + 'T00:00:00Z');
  const firstDay = $derived(g?.batch_days?.[0] ? day0(g.batch_days[0]) : '');
  const cadence = $derived(g ? every(g.check_minutes) : 'every hour');
  const checks = $derived(g ? `${g.broken_after} ${g.check_minutes === 60 ? 'hourly ' : ''}checks in a row` : 'several checks in a row');
  const horizon = $derived(g?.horizon_days ?? 7);
  const list = (xs: string[]) => (xs.length > 1 ? xs.slice(0, -1).join(', ') + ' and ' + xs[xs.length - 1] : (xs[0] ?? ''));

  const NOTE = $derived([
    ['Look', "Mandate only uses numbers it can check on CoinGecko. They are holders, the 10 largest wallets' share and the creator's share. They also include who can make or freeze the coin, money in pools, trading, and price against SOL or Bitcoin."],
    ['Call and conditions', `One call for the next ${horizon} days against SOL. The coin ends more than 5 points ahead, more than 5 points behind, or within 5 points. Then 3 to 5 conditions that would prove it wrong, using those numbers only.`],
    ['The doubter', 'The part of the agent that argues the other side writes the case against at the same time.'],
    ['Checked and fingerprinted', 'Code checks every number in the note against CoinGecko. A note that fails is never shown. Its fingerprint goes to Solana before anyone knows the outcome.'],
    ['Checked every day', `${g ? `Each day from ${hourUTC(g.daily_check_hour)} UTC` : 'Once a day'}, each condition is within limit, close to its limit, broken, or could not check. If one breaks, its coin page shows what changed. Mandate only ever prepares; you sign in your own wallet.`]
  ]);
  const CU = $derived([
    ['Who must sign', 'Signers who must approve, signers you could lose, the waiting time before money moves, who can change the signers, amounts a member can spend alone', 'Solana, checked against the Solana Operational Security Standard'],
    ['Money', 'What each token is worth, its share, how far a sale would drop its price', 'Solana for balances; CoinGecko for prices and pools'],
    ['Runway', 'How many months the stablecoins last at what left the treasury over 90 days, apart from swaps', 'Solana for transfers; CoinGecko for prices'],
    ['On a bad market day', `What you hold now, with each token falling as far as it fell on ${g?.market_days?.length ? list(g.market_days) : 'two bad market days'}`, 'CoinGecko price history']
  ]);
  const STAGES = $derived([
    ['Found', `A rule was outside its limit on ${checks}. Every member gets a message.`],
    ['Looked into', 'The agent looks at prices, trading and holders. One part of it argues for doing nothing.'],
    ['Fix waiting', 'The agent proposes the fix in Squads with a key that can propose and nothing else.'],
    ['Signed', 'Your signers approve or reject it in Squads. If nobody signs, nothing moves.'],
    ['Back within limit', `The next ${g?.check_minutes === 60 ? 'hourly ' : ''}check finds the rule within its limit again.`]
  ]);
  const ACTS: [string, boolean, boolean][] = [
    ['Run a check-up', true, true],
    ['Check your rules every hour', true, false],
    ['Propose a fix in Squads', true, true],
    ['Approve or reject a fix', false, true],
    ['Move money', false, true],
    ['Change your rules', false, true],
    ['Stop everything', false, true]
  ];

  // the watch set: the frozen list's symbols, and "20 a day on 5, 6 and 7 December" from the coins' batch days
  const SHOWN = 16;
  const coins = $derived(ws?.coins ?? []);
  const perDay = $derived.by(() => {
    const m = new Map<string, number>();
    for (const x of coins) m.set(x.batch_date, (m.get(x.batch_date) ?? 0) + 1);
    const keys = [...m.keys()], n = [...m.values()];
    if (!n.length || n.some((k) => k !== n[0])) return '';
    // batch dates are "5 Dec 2026"; said as "5, 6 and 7 December" when they share a month
    const one = keys.every((k) => k.split(' ').slice(1).join(' ') === keys[0].split(' ').slice(1).join(' '));
    const month = firstDay.split(' ')[1] ?? '';
    return one && month ? `${n[0]} a day on ${list(keys.map((k) => k.split(' ')[0]))} ${month}` : `${n[0]} a day on ${list(keys)}`;
  });

  // a term's link from a help mark (/guide#w-{slug}) lands on its entry
  onMount(async () => {
    const h = page.url.hash;
    if (!/^#w-/.test(h)) return;
    await tick();
    const hit = document.getElementById(decodeURIComponent(h.slice(1)));
    const el = hit?.closest('dt') ?? hit;
    if (el) {
      el.scrollIntoView({ block: 'center' });
      el.classList.add('w-hit');
    }
  });
</script>

<PublicFrame title="How it works · Mandate">
  <Screen title="How it works" sample={false}
    verdict="Mandate writes down what would prove each call wrong, then checks it every day."
    sub={"For a wallet or a coin: a note and its conditions. For a team's Squads: the check-up, rules checked " + cadence + ", and fixes your signers approve in Squads. Nothing needs a sign-in to look."}>
    <div class="gd">
      <section class="sheet" aria-label="How a note is written and checked">
        <div class="bar"><span>How a note is written and checked <Help label="How a note is written and checked" /></span></div>
        <ol class="five">{#each NOTE as [a, b] (a)}<li><b>{a}</b>{b}</li>{/each}</ol>
        <div class="pad"><p class="muted small">Every call is checked on the <a class="link" href="/record">Record</a> once it is {horizon} days old, right or wrong.{#if firstDay} Nothing on the Record is older than {firstDay}.{/if}</p></div>
      </section>

      <section class="sheet" aria-label="The watch set">
        <div class="bar"><span>The watch set <Help label="The watch set" /></span>{#if ws?.frozen && ws.frozen_at}<span class="faint wt">Frozen on {longDay(ws.frozen_at)}</span>{:else if ws}<span class="faint wt">{ws.sentence}</span>{/if}</div>
        <div class="pad">
          <p>The Record is not made of coins picked by hand. Mandate writes notes on a list set by a rule.{#if ws} {ws.rule}{/if}{#if perDay} {perDay}, plus the holdings of the sample wallet.{/if} The rule, step by step, is on the <a class="link" href="/record#rule">Record</a>.</p>
          {#if coins.length}<p class="set">{coins.slice(0, SHOWN).map((c) => c.symbol).join(' · ')}{#if coins.length > SHOWN} · and {coins.length - SHOWN} more{/if}</p>{/if}
        </div>
      </section>

      <section class="sheet" aria-label="The check-up">
        <div class="bar"><span>The check-up: what it looks at <Help label="The check-up: what it looks at" /></span></div>
        <table class="tbl cu"><thead><tr><th>Part</th><th>What it looks at</th><th>From</th></tr></thead><tbody>
          {#each CU as [a, b, c] (a)}<tr><td>{a}</td><td>{b}</td><td class="muted">{c}</td></tr>{/each}
        </tbody></table>
        <div class="pad">
          <p>A plain wallet gets the money, runway and market days. Mandate only checks who must sign for a Squads. You can share a check-up by link. The link shows the numbers from that moment and never a team's name.{#if g} Anyone can run {g.checkups_per_day} check-ups a day.{/if}</p>
          <div><a class="btn" href="/"><Icon name="look" />Check this address</a></div>
        </div>
      </section>

      <section class="sheet" aria-label="When a rule breaks">
        <div class="bar"><span>After Check this every hour: when a rule breaks <Help label="After Check this every hour: when a rule breaks" /></span></div>
        <ol class="five">{#each STAGES as [a, b] (a)}<li><b>{a}</b>{b}</li>{/each}</ol>
      </section>

      <div class="two3">
        <section class="sheet" aria-label="What Mandate never does without you">
          <div class="bar"><span>What Mandate never does without you <Help label="What Mandate never does without you" /></span></div>
          <table class="tbl acts"><thead><tr><th>Act</th><th>Mandate</th><th>Your team</th></tr></thead><tbody>
            {#each ACTS as [a, m, t] (a)}<tr><td>{a}</td><td><span class="yn" class:no={!m}><Icon name={m ? 'check' : 'cross'} />{m ? 'Yes' : 'No'}</span></td><td><span class="yn" class:no={!t}><Icon name={t ? 'check' : 'cross'} />{t ? 'Yes' : 'No'}</span></td></tr>{/each}
          </tbody></table>
          <div class="pad"><p class="muted small">Mandate only ever proposes; a person approves in Squads. The agent can never sign or move money. You can stop everything from Controls.</p></div>
        </section>

        <section class="sheet" aria-label="For your team">
          <div class="bar"><span>For your team: controls and costs <Help label="For your team: controls and costs" /></span></div>
          <div class="pad links">
            {#if teamId}
              <a class="link" href="/t/{teamId}/controls">Controls: the stop switch, the agent's key and members</a>
              <a class="link" href="/t/{teamId}/controls">What the agent costs, and its daily limit</a>
              <a class="link" href="/t/{teamId}/reviews">Closer looks: the agent going over the treasury</a>
            {/if}
            <a class="link" href={app.signedIn ? '/account' : '/?signin=1'}>Your account and where you are signed in</a>
            {#if g}<p class="muted small">A team can let the agent spend up to {usd(g.max_daily_ai_usd)} a day on AI and propose up to {g.max_proposals_per_day} fixes a day.{#if teamId && !own} The links above open the sample team.{/if}</p>{/if}
          </div>
        </section>

        <section class="sheet" aria-label="Where the data comes from">
          <div class="bar"><span>Where the data comes from <Help label="Where the data comes from" /></span></div>
          <div class="pad">
            <p>Balances, signers, waiting times and every fix come from Solana. Prices, pools and price history come from CoinGecko. Mandate does not read news.</p>
            <p>Select any dotted number to see its source. Times are UTC.</p>
            <p class="faint small">Data by <a href="https://www.coingecko.com/en/api" rel="noopener noreferrer" target="_blank">CoinGecko API</a> · Who must sign checked against the <a href="https://publish.obsidian.md/sos/standard/wiki/squads" rel="noopener noreferrer" target="_blank">Solana Operational Security Standard</a></p>
          </div>
        </section>
      </div>

      <section class="sheet" aria-label="All terms">
        <div class="bar"><span>All terms <Help label="All terms" /></span></div>
        <dl class="words">
          {#each terms as t (t.term)}<dt id="w-{slugOf(t.term)}">{#each oldSlugs.get(t.term) ?? [] as o (o)}<span id="w-{o}"></span>{/each}{t.term}</dt><dd>{t.def}</dd>{/each}
        </dl>
      </section>
      <p class="faint small">Times are UTC</p>
    </div>
  </Screen>
</PublicFrame>

<style>
  /* S14, from the prototype's guide.html */
  .gd { display: grid; gap: var(--s4); max-width: 1080px; }
  .bar { display: flex; justify-content: space-between; gap: 8px 16px; flex-wrap: wrap; padding: 12px 18px; font-weight: 600; border-bottom: 1px solid var(--rule); }
  .bar span { display: inline-flex; align-items: center; gap: 6px; }
  .bar .wt { font-weight: 500; }
  .pad { padding: 14px 18px 18px; display: grid; gap: 10px; line-height: 1.55; }
  .pad p { margin: 0; }
  .small { font-size: 14px; }
  .faint.small { font-size: 13px; }
  .set { font-family: var(--f-machine); font-size: 13px; line-height: 1.8; }
  .tbl { width: 100%; }
  .tbl td, .tbl th { vertical-align: top; }
  .tbl td:first-child { font-weight: 600; white-space: nowrap; }
  .five { list-style: none; margin: 0; padding: 14px 18px 18px; display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); gap: 10px; counter-reset: s; }
  .five li { background: var(--stock); border-radius: var(--r-lg); padding: 12px; display: grid; gap: 6px; align-content: start; counter-increment: s; font-size: 14px; line-height: 1.45; color: var(--ink-soft); }
  .five li b { color: var(--ink); font-weight: 600; display: flex; gap: 8px; align-items: center; }
  .five li b::before { content: counter(s); width: 22px; height: 22px; border-radius: 50%; display: grid; place-items: center; font-size: 12px; background: var(--accent-tint); color: var(--accent-ink); flex: none; }
  .two3 { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: var(--s4); align-items: start; }
  .yn { display: inline-flex; gap: 6px; align-items: center; font-weight: 500; color: var(--accent-ink); }
  .yn.no { color: var(--ink-soft); }
  .yn :global(svg) { width: 14px; height: 14px; }
  .links { gap: 8px; font-size: 14px; }
  .words { margin: 0; padding: 6px 18px 14px; display: grid; grid-template-columns: minmax(120px, 0.4fr) 1fr; }
  .words dt { font-weight: 600; padding: 10px 12px 10px 0; border-top: 1px solid var(--rule); scroll-margin-top: 96px; }
  .words dd { margin: 0; padding: 10px 0; border-top: 1px solid var(--rule); color: var(--ink-soft); line-height: 1.5; }
  .words dt:first-of-type, .words dd:first-of-type { border-top: 0; }
  .words :global(dt.w-hit), .words :global(dt.w-hit + dd) { background: var(--accent-tint); }
  @media (max-width: 1023px) {
    .five { grid-template-columns: minmax(0, 1fr); }
    .two3 { grid-template-columns: minmax(0, 1fr); }
    .tbl td:first-child { white-space: normal; }
    .words { grid-template-columns: minmax(0, 1fr); }
    .words dd { border-top: 0; padding-top: 0; }
  }
</style>
