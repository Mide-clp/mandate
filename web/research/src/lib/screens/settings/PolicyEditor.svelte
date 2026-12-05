<!--
  PolicyEditor: which AI does each job (the model policy, plain language). One block per job: its name and what it
  does, then the ordered list the worker walks top to bottom, taking the first AI that is working, has its key and
  fits the budget left (Tried top to bottom; a paused AI is skipped). Each row: a drag handle, the rank, the model and
  its company, the cost tier, the key and the company's state, and up and down buttons (the keyboard path; drag is
  the pointer shortcut). The row the worker would pick now carries "Picked now". Moving rows marks them with their
  old rank and opens the save bar, which names every change before the rung 2 dialog. Nothing is sent until Save.
  Each job also says in a live sentence what would run right now and roughly what it costs (resolved).
  One model from each AI service per job (13 Oct 2026): each row picks its model from the ones that service lists, has a
  price for and can do the job, and has its own switch: a row turned off is never used for this job, and its service
  stays out of the job's automatic fallback too. A service the job's list does not name shows under it, with Add (its
  model of the job's tier); a service that cannot do the job says why and is skipped. Under the list, the effective
  order now: the rows, then the services the automatic fallback adds when one reaches its cap ("Move to another AI
  service when one reaches its cap"), each with its state. A second row of the same service (an older policy) can be
  removed. A proposal (from a bulk action or a preset) loads as unsaved changes, so the same save bar and dialog apply.
  Props: tasks (PolicyTask[]), providers (PolicyProvider[]), shareLeft (0 to 1 of today's budget left, null when
  unknown), tierShare, onsave(tasks, changes), catalog (the usable models, optional), resolved (the live answer per
  job, optional), proposal (a policy to load as unsaved changes, optional).
-->
<script lang="ts">
  import type { PolicyTask, PolicyProvider, PolicyEntry } from '#lib/api';
  import type { CatalogModel, ChainLink, Resolved, TaskInfo, JobSize } from '#lib/api/settings';
  import Tip from '#lib/components/tips/Tip.svelte';
  import { estimateUsd, formatUsd } from '#lib/money';
  import Button from '#lib/components/Button.svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  import { flashOnChange } from '#lib/motion/flash';
  import GrowPill from './controls/GrowPill.svelte';
  import { task as taskWords, tier as tierWords, modelName, service, serviceState } from '#lib/screens/money/words';

  let { tasks, providers, shareLeft, tierShare, onsave, catalog = [], taskInfo = [], resolved = [], proposal = null, sizes = [] }: {
    tasks: PolicyTask[]; providers: PolicyProvider[]; shareLeft: number | null; tierShare: Record<string, number>;
    onsave: (tasks: PolicyTask[], changes: string[]) => void; catalog?: CatalogModel[]; taskInfo?: TaskInfo[]; resolved?: Resolved[];
    proposal?: PolicyTask[] | null; sizes?: JobSize[];
  } = $props();

  // Prices (model_prices, through the catalog) and a rough cost per job from the median tokens of that job's runs.
  const modelOf = (p: string, m: string) => catalog.find((c) => c.provider === p && c.model === m);
  const priceOf = (e: PolicyEntry) => modelOf(e.provider, e.model)?.price ?? null;
  const money = (v: string | null | undefined) => (v == null ? null : Number(v) >= 1 ? formatUsd(v) : `$${Number(v).toFixed(Number(v) < 0.1 ? 3 : 2)}`);
  function priceLine(e: PolicyEntry): string | null {
    const pr = priceOf(e);
    if (!pr) return null;
    const cr = money(pr.cache_read_per_m);
    return `${money(pr.input_per_m)} in, ${money(pr.output_per_m)} out${cr && Number(pr.cache_read_per_m) > 0 ? `, ${cr} cache read` : ''} per 1M tokens`;
  }
  function jobCost(task: string, e: PolicyEntry): number | null {
    const pr = priceOf(e);
    const sz = sizes.find((x) => x.task === task);
    if (!pr || !sz || sz.runs === 0) return null;
    const r = (n: number, rate: string | null) => (rate ? (n * Number(rate)) / 1_000_000 : 0);
    return (r(sz.uncached_input, pr.input_per_m) + r(sz.output, pr.output_per_m) + r(sz.cache_read, pr.cache_read_per_m) + r(sz.cache_write, pr.cache_write_per_m)) * sz.sessions_per_job;
  }
  /** "about $0.004 a quick screen" in the estimate words (estimateUsd, as the core and Sign-off say it), or why there
   * is no figure; never "under $0.001". */
  function costLine(task: string, e: PolicyEntry): string {
    const sz = sizes.find((x) => x.task === task);
    if (!priceOf(e)) return '';
    if (!sz) return '';
    if (sz.runs === 0) return 'no recent runs to size it on';
    const c = jobCost(task, e);
    return c === null ? '' : `about ${estimateUsd(c)} ${sz.per}`;
  }
  /** Cheapest and dearest entry of one job, by cost per job when runs exist, else by headline price. */
  function extremes(t: PolicyTask): { low: number; high: number } {
    const score = (e: PolicyEntry) => { const c = jobCost(t.task, e); if (c !== null) return c; const p = priceOf(e); return p ? Number(p.input_per_m ?? 0) * 3 + Number(p.output_per_m ?? 0) : null; };
    const xs = t.entries.map(score);
    const ok = xs.map((x, i) => [x, i] as const).filter(([x]) => x !== null) as [number, number][];
    if (ok.length < 2) return { low: -1, high: -1 };
    const low = ok.reduce((a, b) => (b[0] < a[0] ? b : a))[1];
    const high = ok.reduce((a, b) => (b[0] > a[0] ? b : a))[1];
    return low === high ? { low: -1, high: -1 } : { low, high };
  }

  const idOf = (e: PolicyEntry) => `${e.provider}:${e.model}`;
  const clone = (t: PolicyTask[]) => t.map((x) => ({ task: x.task, entries: x.entries.map((e) => ({ ...e })) }));
  let draft = $state<PolicyTask[]>([]);
  let base = $state('');
  $effect(() => { const s = JSON.stringify(tasks); if (s !== base) { base = s; draft = clone(tasks); } });
  let loaded = $state('');
  $effect(() => { const s = proposal ? JSON.stringify(proposal) : ''; if (s && s !== loaded) { loaded = s; draft = clone(proposal!); } });

  const ord = (n: number) => `${n}${n % 10 === 1 && n % 100 !== 11 ? 'st' : n % 10 === 2 && n % 100 !== 12 ? 'nd' : n % 10 === 3 && n % 100 !== 13 ? 'rd' : 'th'}`;
  const was = (t: string, e: PolicyEntry) => (tasks.find((x) => x.task === t)?.entries.findIndex((y) => idOf(y) === idOf(e)) ?? -1);
  const sig = (es: PolicyEntry[]) => es.map((e) => `${idOf(e)}:${e.tier}:${e.off ? 'off' : 'on'}`).join();
  const changes = $derived.by(() => {
    const out: string[] = [];
    for (const t of draft) {
      const orig = tasks.find((x) => x.task === t.task);
      if (!orig) continue;
      if (sig(orig.entries) === sig(t.entries)) continue;
      const [name] = taskWords(t.task);
      let added = t.entries.filter((e) => !orig.entries.some((o) => idOf(o) === idOf(e)));
      let removed = orig.entries.filter((o) => !t.entries.some((e) => idOf(o) === idOf(e)));
      // a row whose model changed reads as one change, not an add and a drop
      const swapped = added.flatMap((a) => { const r = removed.find((x) => x.provider === a.provider); return r ? [[a, r] as const] : []; });
      added = added.filter((a) => !swapped.some(([x]) => x === a));
      removed = removed.filter((r) => !swapped.some(([, y]) => y === r));
      const retiered = t.entries.filter((e) => orig.entries.some((o) => idOf(o) === idOf(e) && o.tier !== e.tier));
      const toggled = t.entries.filter((e) => orig.entries.some((o) => idOf(o) === idOf(e) && !!o.off !== !!e.off));
      const parts: string[] = [];
      if (swapped.length) parts.push(swapped.map(([a, r]) => `${modelName(a.model)} instead of ${modelName(r.model)}`).join(', '));
      if (added.length) parts.push(`adds ${added.map((e) => modelName(e.model)).join(', ')}`);
      if (removed.length) parts.push(`drops ${removed.map((e) => modelName(e.model)).join(', ')}`);
      if (retiered.length) parts.push(retiered.map((e) => `${modelName(e.model)} now ${tierWords(e.tier)[0].toLowerCase()}`).join(', '));
      for (const e of toggled) parts.push(`${e.off ? 'turns off' : 'turns on'} ${service(e.provider)}`);
      const first = t.entries[0];
      if (first && orig.entries[0] && idOf(orig.entries[0]) !== idOf(first)) parts.unshift(`tries ${modelName(first.model)} first (was ${modelName(orig.entries[0].model)})`);
      else if (!parts.length) parts.push(`new order ${t.entries.map((e) => modelName(e.model)).join(', ')}`);
      out.push(`${name}: ${parts.join('; ')}.`);
    }
    return out;
  });
  const emptyJob = $derived(draft.find((t) => t.entries.length === 0 || t.entries.every((e) => e.off)));

  const prov = (p: string) => providers.find((x) => x.provider === p);
  function why(e: PolicyEntry): { ok: boolean; word: string } {
    if (e.off) return { ok: false, word: 'Off for this job' };
    const p = prov(e.provider);
    if (p && p.enabled === false) return { ok: false, word: 'Turned off by you' };
    if (p?.state === 'over_cap') return { ok: false, word: 'At its own cap' };
    if (p) { const st = serviceState(p); if (st.credit || !p.usable) return { ok: false, word: st.word }; }
    if (p && p.key === 'unknown') return { ok: true, word: 'Key not seen yet' };
    const need = tierShare[e.tier] ?? 0;
    if (shareLeft !== null && shareLeft < need) return { ok: false, word: 'Needs more budget left' };
    return { ok: true, word: 'Ready' };
  }
  const picked = (t: PolicyTask) => t.entries.findIndex((e) => why(e).ok);
  const keyWord = (p: PolicyProvider | undefined) => (!p ? 'not known' : p.key === 'mounted' ? 'Key mounted' : p.key === 'seen' ? 'Key works' : 'Key not seen');

  function move(ti: number, from: number, to: number) {
    const list = draft[ti].entries;
    if (to < 0 || to >= list.length || from === to) return;
    const [x] = list.splice(from, 1);
    list.splice(to, 0, x);
    draft[ti].entries = [...list];
  }
  function remove(ti: number, i: number) { draft[ti].entries = draft[ti].entries.filter((_, j) => j !== i); }
  function setTier(ti: number, i: number, tier: string) { draft[ti].entries[i] = { ...draft[ti].entries[i], tier }; draft[ti].entries = [...draft[ti].entries]; }
  function setModel(ti: number, i: number, model: string) { draft[ti].entries[i] = { ...draft[ti].entries[i], model }; draft[ti].entries = [...draft[ti].entries]; }
  function setOff(ti: number, i: number, off: boolean) {
    const e = { ...draft[ti].entries[i] };
    if (off) e.off = true; else delete e.off;
    draft[ti].entries[i] = e;
    draft[ti].entries = [...draft[ti].entries];
  }
  // One model from each AI service per job: the services in the console's order, each one's model of a tier (the
  // core's settings.TierModels and the worker's fallback.TIER_MODELS), and the cost class of each model.
  const SERVICES = ['deepseek', 'google', 'anthropic'];
  const TIER_MODELS: Record<string, Record<string, string>> = {
    deepseek: { cheap: 'deepseek-flash', standard: 'deepseek-v4-pro', deep: 'deepseek-v4-pro' },
    google: { cheap: 'gemini-3.8-flash', standard: 'gemini-3.8-flash', deep: 'gemini-3.8-flash' },
    anthropic: { cheap: 'claude-haiku-5-5', standard: 'claude-sonnet-5-5', deep: 'claude-opus-5-5' },
  };
  const MODEL_TIER: Record<string, string> = {
    'deepseek-flash': 'cheap', 'deepseek-v4-flash': 'cheap', 'deepseek-v4-pro': 'standard', 'gemini-3.8-flash': 'cheap', 'gemini-3.5-flash': 'standard',
    'claude-haiku-5-5': 'cheap', 'claude-sonnet-5-5': 'standard', 'claude-opus-5-5': 'deep',
  };
  const infoOf = (t: string) => taskInfo.find((x) => x.task === t);
  /** Why a service cannot do a job here (the core's words), or '' when it can. */
  const cannot = (t: string, p: string) => resolved.find((r) => r.task === t)?.cannot?.[p]
    ?? (infoOf(t) && !infoOf(t)!.runners.includes(p) ? `cannot do ${taskWords(t)[0].toLowerCase()} here` : '');
  const fits = (t: string, m: CatalogModel) => m.usable && (infoOf(t)?.needs ?? []).every((n) => m.capabilities[n] !== false) && m.capabilities.text !== false;
  /** The models a row may pick: the ones its service lists, has a price for and can do the job, and the row's own. */
  function modelsFor(t: string, e: PolicyEntry): { model: string; label: string }[] {
    const out = catalog.filter((m) => m.provider === e.provider && fits(t, m)).map((m) => ({ model: m.model, label: m.display_name && m.display_name !== m.model ? m.display_name.replace(/-/g, ' ') : modelName(m.model) }));
    if (!out.some((m) => m.model === e.model)) out.unshift({ model: e.model, label: modelName(e.model) });
    return out;
  }
  const jobTier = (t: PolicyTask) => t.entries.find((e) => !e.off)?.tier ?? 'cheap';
  const missing = (t: PolicyTask) => SERVICES.filter((p) => !t.entries.some((e) => e.provider === p));
  const dup = (t: PolicyTask, e: PolicyEntry) => t.entries.filter((x) => x.provider === e.provider).length > 1;
  function addService(ti: number, p: string) {
    const t = draft[ti];
    const model = TIER_MODELS[p]?.[jobTier(t)] ?? TIER_MODELS[p]?.cheap;
    if (!model) return;
    draft[ti].entries = [...t.entries, { provider: p, model, tier: MODEL_TIER[model] ?? jobTier(t) }];
  }
  const chainOf = (t: string): ChainLink[] => resolved.find((r) => r.task === t)?.chain ?? [];
  function linkWord(l: ChainLink): string {
    switch (l.state) {
      case 'runs': return 'runs now';
      case 'ready': return 'backup';
      case 'off': return 'service off';
      case 'row_off': return 'off for this job';
      case 'over_cap': return 'at its cap';
      default: return l.reason || l.state;
    }
  }
  const sentence = (t: string) => resolved.find((r) => r.task === t)?.sentence ?? '';
  let drag = $state<{ ti: number; i: number } | null>(null);
  let over = $state<{ ti: number; i: number } | null>(null);
  function drop(ti: number, i: number) { if (drag && drag.ti === ti) move(ti, drag.i, i); drag = null; over = null; }
  function moveKey(e: KeyboardEvent, ti: number, i: number) {
    if (!e.altKey || (e.key !== 'ArrowUp' && e.key !== 'ArrowDown')) return;
    e.preventDefault();
    const to = e.key === 'ArrowUp' ? i - 1 : i + 1;
    move(ti, i, to);
    requestAnimationFrame(() => document.querySelector<HTMLElement>(`[data-task="${draft[ti].task}"] li:nth-child(${Math.max(1, Math.min(draft[ti].entries.length, to + 1))})`)?.focus());
  }
</script>

<div class="pol" data-component="PolicyEditor">
  {#each draft as t, ti (t.task)}
    {@const [name, line] = taskWords(t.task)}
    {@const pick = picked(t)}
    {@const ex = extremes(t)}
    <section class="task" data-task={t.task} aria-labelledby={`task-${t.task}`}>
      <div class="task-head">
        <h3 class="t-body name" id={`task-${t.task}`}>{name}</h3>
        <p class="t-secondary muted">{line}</p>
        {#if sentence(t.task)}<p class="t-secondary now" data-now={t.task}>{sentence(t.task)}</p>{/if}
      </div>
      <ol class="entries" aria-label={`${name}, tried top to bottom`}>
        {#each t.entries as e, i (idOf(e))}
          {@const w = why(e)}
          {@const p = prov(e.provider)}
          {@const old = was(t.task, e)}
          <!-- The row is focusable so Alt and the arrows reorder it from the keyboard; its Up, Down and Remove buttons are the
               labelled path for assistive tech, and the row's own label names that shortcut. -->
          <!-- svelte-ignore a11y_no_noninteractive_element_interactions, a11y_no_noninteractive_tabindex -->
          <li draggable="true" tabindex="0" aria-label={`${ord(i + 1)}: ${modelName(e.model)} from ${service(e.provider)}, ${tierWords(e.tier)[0]} tier, ${w.word}. Alt and arrow keys move it.`}
            data-moved={old !== i ? 'true' : undefined} data-off={e.off ? 'true' : undefined} data-provider={e.provider} data-over={over?.ti === ti && over.i === i ? 'true' : undefined} data-picked={i === pick ? 'true' : undefined}
            ondragstart={(ev) => { drag = { ti, i }; ev.dataTransfer?.setData('text/plain', idOf(e)); }}
            ondragover={(ev) => { if (drag?.ti === ti) { ev.preventDefault(); over = { ti, i }; } }}
            ondragleave={() => { if (over?.ti === ti && over.i === i) over = null; }}
            ondrop={(ev) => { ev.preventDefault(); drop(ti, i); }} ondragend={() => { drag = null; over = null; }}
            onkeydown={(ev) => moveKey(ev, ti, i)}>
            <span class="grip" aria-hidden="true"></span>
            <span class="t-data rank" use:flashOnChange={i}>{i + 1}</span>
            <span class="who">
              {#if catalog.length}
                {@const opts = modelsFor(t.task, e)}
                <select class="model pick" aria-label={`Model from ${service(e.provider)} for ${name}`} value={e.model} data-model-pick={e.provider}
                  onchange={(ev) => setModel(ti, i, ev.currentTarget.value)}>
                  {#each opts as m (m.model)}<option value={m.model}>{m.label}</option>{/each}
                </select>
              {:else}
                <span class="model">{modelName(e.model)}</span>
              {/if}
              <span class="t-caption muted">{service(e.provider)} · {keyWord(p)}{old !== i && old >= 0 ? ` · was ${ord(old + 1)}` : ''}</span>
              {#if catalog.length}
                {#if priceLine(e)}
                  <span class="t-caption price" data-price>
                    <Tip text="A token is a piece of a word, about three quarters of one on average. Prices are per million tokens read in or written out; cache reads are text the service remembers from earlier and charges less for.">
                      {#snippet trigger(tp)}<span {...tp} class="tok">{priceLine(e)}</span>{/snippet}
                    </Tip>
                    {#if costLine(t.task, e)}<span class="cost"> · {costLine(t.task, e)}</span>{/if}
                    {#if i === ex.low}<span class="cue" data-cue="cheapest">Cheapest here</span>{:else if i === ex.high}<span class="cue" data-cue="dearest">Dearest here</span>{/if}
                  </span>
                {:else}
                  <span class="t-caption noprice" data-noprice>No price yet: a job cannot use it until it has one</span>
                {/if}
              {/if}
            </span>
            <select class="t-caption tier" data-tier={e.tier} aria-label={`Tier for ${modelName(e.model)}: ${tierWords(e.tier)[1]}`} value={e.tier}
              onchange={(ev) => setTier(ti, i, ev.currentTarget.value)}>
              {#each ['cheap', 'standard', 'deep'] as tr (tr)}<option value={tr}>{tierWords(tr)[0]}</option>{/each}
            </select>
            <button type="button" class="rowsw" role="switch" aria-checked={!e.off} data-row-switch={e.provider}
              aria-label={`Use ${modelName(e.model)} from ${service(e.provider)} for ${name}`} onclick={() => setOff(ti, i, !e.off)}>
              <span class="track" aria-hidden="true"><span class="thumb"></span></span>
            </button>
            <span class="state t-secondary" data-ok={w.ok ? 'true' : 'false'}>
              {#if i === pick}<Glyph name="check" />Picked now{:else}{w.ok ? 'Backup' : w.word}{/if}
            </span>
            <span class="moves">
              <Button size="sm" glyph="chevron-up" iconOnly aria-label={`Move ${modelName(e.model)} up`} unavailable={i === 0 ? 'Already first.' : undefined} onclick={() => move(ti, i, i - 1)}>Up</Button>
              <Button size="sm" glyph="chevron-down" iconOnly aria-label={`Move ${modelName(e.model)} down`} unavailable={i === t.entries.length - 1 ? 'Already last.' : undefined} onclick={() => move(ti, i, i + 1)}>Down</Button>
              {#if dup(t, e)}<Button size="sm" glyph="circle-x" iconOnly aria-label={`Remove ${modelName(e.model)} from ${name}`} onclick={() => remove(ti, i)}>Remove</Button>{/if}
            </span>
          </li>
        {/each}
      </ol>
      {#if missing(t).length}
        <ul class="missing" aria-label={`Services not in ${name}`}>
          {#each missing(t) as sv (sv)}
            {@const why = cannot(t.task, sv)}
            <li data-missing={sv} data-cannot={why ? 'true' : undefined}>
              {#if why}
                <span class="t-secondary">{service(sv)} {why}, so it is skipped for this job.</span>
              {:else}
                <span class="t-secondary">{service(sv)} is not in this list; the automatic fallback tries it last.</span>
                <Button size="sm" variant="link" onclick={() => addService(ti, sv)}>{`Add ${modelName(TIER_MODELS[sv][jobTier(t)])}`}</Button>
              {/if}
            </li>
          {/each}
        </ul>
      {/if}
      {#if chainOf(t.task).length}
        <p class="t-caption chain" data-chain={t.task}>
          <span class="muted">Tried now:</span>
          {#each chainOf(t.task) as l, k (`${l.provider}/${l.model}/${k}`)}
            <span class="lk" data-link-state={l.state} data-auto={l.auto ? 'true' : undefined}>{k + 1}. {l.name}, {linkWord(l)}{l.auto ? ' (added automatically)' : ''}</span>
          {/each}
        </p>
      {/if}
    </section>
  {/each}

  {#if changes.length}
    <div class="savebar" role="region" aria-label="Unsaved changes" data-savebar>
      <div class="sb-text">
        <p class="t-label">{changes.length} {changes.length === 1 ? 'change' : 'changes'} not saved</p>
        <ul class="t-secondary">{#each changes as c (c)}<li>{c}</li>{/each}</ul>
      </div>
      <div class="sb-act">
        <Button variant="link" onclick={() => (draft = clone(tasks))}>Discard</Button>
        {#if emptyJob}<p class="t-caption err">{taskWords(emptyJob.task)[0]} has no AI turned on; its jobs would wait forever. Turn one on first.</p>
        {:else}<GrowPill label="Save the new order" onclick={() => onsave(clone(draft), changes)} />{/if}
      </div>
    </div>
  {/if}
</div>

<style>
  .pol { display: grid; gap: var(--size-6); padding-top: var(--size-3); }
  .muted { color: var(--fg-muted); }
  .task { display: grid; gap: var(--size-2); }
  .task-head { display: grid; gap: 2px; }
  .task-head p { margin: 0; }
  .name { margin: 0; font-weight: 500; }
  .entries { margin: 0; padding: 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .entries > li { position: relative; display: grid; grid-template-columns: 12px 20px minmax(0, 1fr) 72px 44px 152px auto; align-items: center; column-gap: var(--size-3); min-height: 48px; padding: var(--size-1) 0; border-bottom: 1px solid var(--border-subtle); outline-offset: -2px; cursor: grab; }
  .entries > li::after { content: ""; position: absolute; inset: 0; background: var(--fg); opacity: 0; pointer-events: none; }
  @media (hover: hover) { .entries > li:hover::after { opacity: var(--layer-hover); } }
  .entries > li:focus-visible { outline: 2px solid var(--ring); }
  .entries > li[data-over="true"] { box-shadow: inset 0 2px 0 var(--fg); }
  .entries > li[data-moved="true"] .rank { color: var(--fg); font-weight: 500; }
  .entries > li[data-picked="true"] { box-shadow: inset 2px 0 0 var(--fg); }
  .entries > li[data-off="true"] { background: var(--bg-subtle); }
  .pick { justify-self: start; max-width: 100%; padding: 0; border: 0; background: none; color: var(--fg); font: inherit; font-weight: 500; cursor: pointer; text-overflow: ellipsis; }
  .pick:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .rowsw { position: relative; z-index: 1; display: inline-grid; place-items: center; min-height: var(--size-8); padding: 0; background: none; border: 0; cursor: pointer; }
  .rowsw:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; border-radius: var(--radius-pill); }
  .track { position: relative; display: inline-flex; align-items: center; width: 36px; height: 20px; padding: 2px; border-radius: var(--radius-pill); border: 1px solid var(--border); background: var(--bg-subtle); }
  .rowsw[aria-checked="true"] .track { background: var(--fg); border-color: var(--fg); }
  .thumb { display: block; width: 14px; height: 14px; border-radius: var(--radius-pill); background: var(--fg-muted); }
  .rowsw[aria-checked="true"] .thumb { transform: translateX(16px); background: var(--bg-app); }
  @media (prefers-reduced-motion: no-preference) { .thumb { transition: transform var(--motion-fast) var(--ease-in-place); } }
  .missing { display: grid; gap: var(--size-1); margin: 0; padding: var(--size-2) 0 0; list-style: none; }
  .missing li { display: flex; flex-wrap: wrap; align-items: center; column-gap: var(--size-2); }
  .missing li[data-cannot="true"] span { color: var(--fg-muted); }
  .chain { display: flex; flex-wrap: wrap; column-gap: var(--size-3); row-gap: 2px; margin: 0; padding-top: var(--size-1); color: var(--fg-muted); }
  .chain .lk[data-link-state="runs"] { color: var(--fg); font-weight: 500; }
  .grip { width: 6px; height: 14px; margin-left: 4px; background-image: radial-gradient(circle, var(--fg-muted) 1px, transparent 1.5px); background-size: 4px 4px; opacity: 0.8; }
  .rank { color: var(--fg-muted); text-align: right; }
  .who { display: grid; min-width: 0; }
  .model { font-weight: 500; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .who .t-caption { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .tier { justify-self: start; padding: 1px var(--size-1); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); color: var(--fg-muted); background: var(--bg-app); font: inherit; font-size: var(--text-label); cursor: pointer; }
  .now { margin: 0; color: var(--fg); }
  .who .price, .who .noprice { white-space: normal; overflow: visible; }
  .price { color: var(--fg-muted); }
  .tok { border-bottom: 1px dotted var(--fg-muted); cursor: pointer; }
  .cue { margin-left: var(--size-2); padding: 0 var(--size-1); border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); color: var(--fg); }
  .noprice { color: var(--fg-danger); }
  .err { margin: 0; color: var(--fg-danger); }
  .tier[data-tier="deep"] { color: var(--fg); border-color: var(--border); }
  .state { display: inline-flex; align-items: center; gap: 6px; white-space: nowrap; color: var(--fg-muted); }
  li[data-picked="true"] .state { color: var(--fg-success); }
  .state[data-ok="false"] { color: var(--fg-danger); }
  .moves { position: relative; z-index: 1; display: inline-flex; gap: var(--size-1); }
  .moves :global(.btn[data-variant="neutral"]) { border-color: transparent; }
  @media (hover: hover) { li:hover .moves :global(.btn[data-variant="neutral"]) { border-color: var(--border-subtle); } }
  li:focus-within .moves :global(.btn[data-variant="neutral"]) { border-color: var(--border-subtle); }
  .savebar { position: sticky; bottom: var(--size-4); z-index: 2; display: flex; align-items: center; justify-content: space-between; gap: var(--size-4); padding: var(--size-3) var(--size-4); border: 1px solid var(--border); border-radius: var(--radius-lg); background: var(--bg-popover); box-shadow: var(--shadow-ambient); }
  .sb-text p { margin: 0; }
  .sb-text ul { margin: var(--size-1) 0 0; padding: 0; list-style: none; }
  .sb-act { display: flex; align-items: center; gap: var(--size-4); flex-shrink: 0; }
  @media (width < 1024px) {
    .entries > li { grid-template-columns: 20px minmax(0, 1fr) auto auto; grid-template-areas: "rank who sw moves" "rank tier tier state"; row-gap: 2px; padding: var(--size-2) 0; }
    .rowsw { grid-area: sw; }
    .grip { display: none; }
    .rank { grid-area: rank; } .who { grid-area: who; } .moves { grid-area: moves; } .state { grid-area: state; justify-self: end; }
    :global(.pol li [data-tier]) { grid-area: tier; }
    .savebar { flex-direction: column; align-items: stretch; bottom: calc(var(--layout-tabbar) + var(--layout-killbar) + var(--size-2)); }
    .sb-act { justify-content: space-between; }
  }
</style>
