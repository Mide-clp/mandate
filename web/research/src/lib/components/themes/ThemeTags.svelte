<!--
  ThemeTags: the themes an asset belongs to, one tag each linking to the theme's page: the theme's name, its role for
  this coin (Leader, Catch-up, Picks and shovels), its status word when it is not Active (Proposed, Weakening,
  Invalidated), and the daily review's stage word (Emerging, Building, Leading, Fading, Ended) when the core sends it.
  Renders nothing when the asset belongs to no theme. Used by the asset page's own small block.
  Props: themes (the core's rows for one subject).
  Hooks: [data-component="ThemeTags"], [data-theme-tag=<slug>][data-status][data-stage], [data-tag-stage].
-->
<script lang="ts">
  import { ROLE_WORD, STAGE_WORD, type SubjectTheme } from '#lib/screens/themes/api';
  let { themes }: { themes: SubjectTheme[] } = $props();
</script>

{#if themes.length}
  <ul class="tags" data-component="ThemeTags">
    {#each themes as t (t.id)}
      <li>
        <a class="tag" href={`/research/themes/${t.slug}`} data-theme-tag={t.slug} data-status={t.status} data-stage={t.stage}>
          <span class="n">{t.name}</span>
          <span class="t-caption r">{ROLE_WORD[t.role]}{t.status !== 'active' ? `, ${t.status_word.toLowerCase()}` : ''}</span>
          {#if t.stage}<span class="st t-micro" data-tag-stage={t.stage}>{t.stage_word || STAGE_WORD[t.stage]}</span>{/if}
        </a>
      </li>
    {/each}
  </ul>
{/if}

<style>
  .tags { display: flex; flex-wrap: wrap; gap: var(--size-2); margin: 0; padding: 0; list-style: none; }
  .tag { display: inline-flex; gap: var(--size-2); min-height: 32px; align-items: center; padding: 0 var(--size-3); border-radius: var(--radius-pill); box-shadow: inset 0 0 0 1px var(--border-strong); color: var(--fg); text-decoration: none; }
  .tag:hover, .tag:focus-visible { box-shadow: inset 0 0 0 2px var(--fg); }
  .n { font-weight: 500; }
  .r { color: var(--fg-muted); }
  .st { padding: 1px 6px; border-radius: var(--radius-md); box-shadow: inset 0 0 0 1px var(--fg); text-transform: uppercase; letter-spacing: var(--tracking-label); }
  .st[data-tag-stage="leading"] { background: var(--fg); color: var(--bg-app); box-shadow: none; }
  .st[data-tag-stage="fading"] { color: var(--fg-warning-strong); box-shadow: inset 0 0 0 1px var(--border-warning); }
  .st[data-tag-stage="ended"], .st[data-tag-stage="emerging"] { color: var(--fg-muted); box-shadow: inset 0 0 0 1px var(--border-strong); }
  .tag[data-status="weakening"] { box-shadow: inset 0 0 0 1px var(--border-warning); }
  .tag[data-status="invalidated"] { box-shadow: inset 0 0 0 1px var(--border-danger); }
</style>
