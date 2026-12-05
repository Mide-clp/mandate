<!--
  TeamTable: the research team (Settings plan, part 2). One row per researcher: whether it argues every case (the four
  researchers can be switched off; the Scout, the Devil's advocate and the Final review always run), its share of the
  case budget, its most steps and its longest time, each beside the agent file's own number. A change saves with
  Undo and applies from the next job. Props: team (Team).
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import Toggle from '../controls/Toggle.svelte';
  import { useSettingsWrite } from '../write';
  import { putKnob, type Team } from '#lib/api/settings';
  import { job } from '#lib/screens/money/words';

  let { team }: { team: Team } = $props();
  const w = useSettingsWrite();
  type Ov = { budget_share?: number; max_turns?: number; wall_seconds?: number };
  let draft = $state<Record<string, Record<string, string>>>({});
  let error = $state('');
  const ov = (n: string): Ov => team.overrides?.[n] ?? {};
  const val = (n: string, k: keyof Ov, scale = 1) => draft[n]?.[k] ?? (ov(n)[k] !== undefined ? String(Math.round(Number(ov(n)[k]) * scale * 10) / 10) : '');
  const set = (n: string, k: string, v: string) => { draft[n] = { ...(draft[n] ?? {}), [k]: v }; };
  const dirty = $derived(Object.keys(draft).length > 0);

  async function toggle(name: string, on: boolean) {
    error = '';
    const next = on ? [...team.roles, name] : team.roles.filter((r) => r !== name);
    const r = await w.run(() => putKnob('research_roles', next), `${job(name)} ${on ? 'now argues' : 'no longer argues'} every case.`, `Undone. ${job(name)} is back as it was.`);
    if (!r.ok) error = r.error;
  }
  async function save() {
    error = '';
    const next: Record<string, Ov> = JSON.parse(JSON.stringify(team.overrides ?? {}));
    for (const [n, f] of Object.entries(draft)) {
      const o: Ov = { ...(next[n] ?? {}) };
      for (const [k, raw] of Object.entries(f)) {
        const t = raw.trim();
        if (t === '') { delete o[k as keyof Ov]; continue; }
        if (!/^\d+(\.\d+)?$/.test(t)) { error = `${job(n)}: numbers only, or empty for the file's own.`; return; }
        o[k as keyof Ov] = k === 'budget_share' ? Number(t) / 100 : Math.round(Number(t));
      }
      if (Object.keys(o).length) next[n] = o; else delete next[n];
    }
    const r = await w.run(() => putKnob('research_team', next), 'Research team limits saved; they apply from the next job.', 'Undone. The research team limits are as they were.');
    if (r.ok) draft = {}; else error = r.error;
  }
</script>

<div class="team" data-component="TeamTable">
  <table class="t">
    <caption class="sr-only">Each researcher, its file defaults and your overrides</caption>
    <thead><tr><th scope="col">Researcher</th><th scope="col">On every case</th><th scope="col">Share of the case budget</th><th scope="col">Most steps</th><th scope="col">Longest time (s)</th></tr></thead>
    <tbody>
      {#each team.agents as a (a.name)}
        <tr data-agent={a.name}>
          <th scope="row"><span class="name">{job(a.name)}</span><span class="t-caption muted">{a.agent_version}</span></th>
          <td data-label="On every case">{#if a.switchable}<Toggle label={`${job(a.name)} on every case`} hideLabel checked={a.on} onchange={(v) => toggle(a.name, v)} />{:else}<span class="t-secondary muted">Always</span>{/if}</td>
          <td data-label="Share %"><input class="in t-data" aria-label={`${job(a.name)} share of the case budget, percent`} inputmode="decimal" placeholder={`${Math.round(a.budget_share * 1000) / 10}%`} value={val(a.name, 'budget_share', 100)} oninput={(e) => set(a.name, 'budget_share', e.currentTarget.value)} /></td>
          <td data-label="Most steps"><input class="in t-data" aria-label={`${job(a.name)} most steps`} inputmode="numeric" placeholder={String(a.max_turns)} value={val(a.name, 'max_turns')} oninput={(e) => set(a.name, 'max_turns', e.currentTarget.value)} /></td>
          <td data-label="Longest time (s)"><input class="in t-data" aria-label={`${job(a.name)} longest time in seconds`} inputmode="numeric" placeholder={String(a.wall_seconds)} value={val(a.name, 'wall_seconds')} oninput={(e) => set(a.name, 'wall_seconds', e.currentTarget.value)} /></td>
        </tr>
      {:else}
        <tr><td colspan="5" class="t-secondary muted">The worker has not reported its researchers yet; they appear after its next job.</td></tr>
      {/each}
    </tbody>
  </table>
  <p class="t-caption muted">Empty boxes use the agent file's own number, shown faintly. {team.note}</p>
  {#if error}<p class="t-caption err" role="alert">{error}</p>{/if}
  <div class="acts">
    <Button unavailable={dirty ? undefined : 'Change a number to save it.'} onclick={save}>Save the limits</Button>
    {#if dirty}<Button variant="link" onclick={() => (draft = {})}>Discard</Button>{/if}
  </div>
</div>

<style>
  .team { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-3); padding-top: var(--size-3); min-width: 0; }
  .t { width: 100%; border-collapse: collapse; }
  /* In the hand each researcher is a small stacked block: name, then its four controls labelled by their own names. */
  @media (width < 768px) {
    thead { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
    .t, tbody, tr { display: block; }
    tr { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--size-2); padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
    tbody th { grid-column: 1 / -1; }
    th, td { border: 0; padding: 0; }
    td::before { content: attr(data-label); display: block; color: var(--fg-muted); font-size: var(--text-label); }
    .in { width: 100%; height: var(--row-touch); }
  }
  th, td { padding: var(--size-2) var(--size-2) var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); text-align: left; vertical-align: middle; font-weight: 400; }
  thead th { color: var(--fg-muted); font-size: var(--text-label); }
  tbody th { display: grid; }
  .name { font-weight: 500; }
  .muted { color: var(--fg-muted); }
  .in { height: var(--size-8); padding: 0 var(--size-2); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); font: inherit; width: 96px; }
  .in:focus-visible { outline: 2px solid var(--ring); outline-offset: 1px; }
  .acts { display: flex; gap: var(--size-3); align-items: center; }
  .err { margin: 0; color: var(--fg-danger); }
  p { margin: 0; }
</style>
