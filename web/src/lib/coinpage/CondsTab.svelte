<!-- Conditions over time, /coin/{id}/conditions: one row a condition with one mark a daily check under a shared date
     header, then what happened, newest first, in the core's words. A row opens the condition in the panel. -->
<script lang="ts">
  import Icon from '$lib/ui/Icon.svelte';
  import { dd, ddt, how, stateNote, STATE, type Condition } from '$lib/desk';
  import { getCoinView } from './view.svelte';
  import StateWord from './StateWord.svelte';

  const v = getCoinView();
  const d = $derived(v.d!);
  const note = $derived(d.note!);
  const DAY = 86400e3;
  const dayOf = (iso: string) => Math.floor(Date.parse(iso) / DAY);
  const days = $derived.by(() => {
    if (!note.written_at) return [] as number[];
    const a = dayOf(note.written_at), b = d.last_check_at ? dayOf(d.last_check_at) : a;
    const out: number[] = [];
    for (let x = a; x <= b && out.length < 60; x++) out.push(x);
    return out;
  });
  const label = (x: number) => String(new Date(x * DAY).getUTCDate());
  const nd = $derived(days.length);
  const tlw = $derived(Math.max(120, Math.min(360, nd * 40)) + 'px');
  const mark = (c: Condition, x: number) => [...c.checks].reverse().find((k) => dayOf(k.at) === x) ?? null;
  const allHold = $derived(d.conditions.length > 0);
  const anyBroken = $derived(d.conditions.some((c) => c.state === 'broken'));
  const open = (n: number) => (v.panel = { kind: 'cond', n });
  const hour = $derived(String(d.check_hour ?? 11).padStart(2, '0') + ':00 UTC');
</script>

<section class="sheet" aria-label="Conditions over time">
  <div class="bar"><span>What would prove it wrong, day by day</span><span class="who">{#if d.daily_checks}{d.daily_checks} daily {d.daily_checks === 1 ? 'check' : 'checks'} since {dd(note.written_at)} · last {ddt(d.last_check_at)}{:else}First check tomorrow from {hour}{/if}</span></div>
  <div class="tl" style="--tlw:{tlw}">
    <div class="hd"><span>Condition</span><span><span class="days" aria-hidden="true" style="--n:{nd}">{#each days as x, i (x)}<span>{i === 0 || i === nd - 1 || nd <= 5 || i % 2 === 0 ? label(x) : ''}</span>{/each}</span></span><span>At the last check</span><span>State</span></div>
    {#each d.conditions as c (c.n)}
      {@const sn = stateNote(c)}
      <button class="row" class:broken={c.state === 'broken'} aria-pressed={v.panel?.kind === 'cond' && v.panel.n === c.n} onclick={() => open(c.n)}>
        <span class="tx"><b>{c.text}</b><small>{c.weight ? c.weight + ' · ' : ''}{how(c)}</small></span>
        <span class="dy">
          <span class="days lbl" style="--n:{nd}" aria-hidden="true">{#each days as x (x)}<span>{label(x)}</span>{/each}</span>
          <span class="days" style="--n:{nd}" role="img" aria-label={c.checks.map((k) => `${dd(k.at)} ${STATE[k.state][0]}`).join(', ') || 'No check yet'}>
            {#each days as x, i (x)}
              {@const k = mark(c, x)}
              {#if i === 0 && !k}<i class="w" title="{dd(note.written_at)}: written, {c.at_freeze}"><Icon name="pen" /></i>
              {:else if !k}<i class="none"></i>
              {:else}<i class={k.state} title="{dd(k.at)}: {STATE[k.state][0]}, {k.display}"><Icon name={STATE[k.state][1]} /></i>{/if}
            {/each}
          </span>
        </span>
        <span class="nw"><b>{c.checks.length ? c.now : c.at_freeze || 'No check yet'}</b>{#if c.limit_text}<small>Limit: {c.limit_text}</small>{/if}</span>
        <span class="stc"><StateWord s={c.state} /><small>{c.state === 'broken' ? sn : `${sn ? sn + ' · ' : ''}Last changed ${c.changed_at ? dd(c.changed_at) : dd(note.written_at)}`}</small></span>
      </button>
    {/each}
  </div>
  <div class="legend"><span class="days"><i class="w"><Icon name="pen" /></i></span><span>Note written</span><span class="days"><i><Icon name="check" /></i></span><span>Within limit</span><span class="days"><i class="out"><Icon name="alert" /></i></span><span>Outside its limit</span><span class="days"><i class="broken"><Icon name="cross" /></i></span><span>Broken</span><span class="days"><i class="unknown"><Icon name="gap" /></i></span><span>Could not check</span></div>
  <p class="note3">{anyBroken ? 'A broken condition stays broken for this note. ' : ''}Select a condition to see its numbers, its limit and what a break would mean.</p>
</section>

<div class="below"><section class="sheet" aria-label="What happened">
  <div class="bar"><span>What happened</span><span class="who">Newest first</span></div>
  {#if d.events.length}
    <ul class="chg">
      {#each d.events as e, i (i)}<li><StateWord s={e.state} text=" " /><span><b style="font-weight:600">{e.head}.</b> {e.text}</span><span class="when">{ddt(e.at)}</span></li>{/each}
      <li><span class="dotm"><Icon name="pen" /></span><span><b style="font-weight:600">Note written.</b> Version {note.version}, with {d.conditions.length} {d.conditions.length === 1 ? 'condition' : 'conditions'}{allHold ? ', all within their limits' : ''}.</span><span class="when">{ddt(note.written_at)}</span></li>
    </ul>
  {:else}
    <p class="muted" style="padding:14px 18px;margin:0">No condition has changed state since the note was written on {dd(note.written_at)}.</p>
  {/if}
</section></div>
