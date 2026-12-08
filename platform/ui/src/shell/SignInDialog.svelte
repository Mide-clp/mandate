<!--
  SignInDialog: the one sign-in, with SignInArt. Thus sign-in looks the same in each app.
  Anatomy: the picture next to the words on desk, and above them on hand. Then:
    the kind label, the title, and one plain sentence that says why;
    one masked token field, with a show and hide toggle and a hint of where the token is;
    an error line in the place of the field;
    Not now (neutral) and Sign in (primary).
  Enter in the field signs in. Pending: Checking..., and Escape and Not now do nothing.
  Success: the lock opens, the title says so, and after a short time the dialog closes (onclose(true)).
  Not now or Escape: onclose(false). Clicks outside never close it.
  It is a native modal dialog, so it is in the top layer over any dialog that is already open.
  Hand: a bottom sheet, with lg buttons stacked and Sign in on top.
  The token goes to signIn one time and is then dropped. Nothing typed is kept.
  A rejected signIn shows errorFor(error), and the lock shakes.
  Props: open, signIn(token), onclose(ok), mark (snippet above the kind, for example the wordmark of an app and PAPER),
  and the words, all from the app (the defaults are neutral and name no file, path or service): kind, title, why,
  fieldLabel, hint, emptyError, successTitle, successWhy, successDetail, pendingWait, notNowLabel, signInLabel,
  checkingLabel, showLabel, errorFor(err).
-->
<script lang="ts">
  import { tick, type Snippet } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import Button from '../components/Button.svelte';
  import Glyph from '../components/Glyph.svelte';
  import SignInArt from '../illustrations/SignInArt.svelte';
  import { motion } from '../motion/motion.svelte';
  import { ui } from '../context/ui.svelte';

  let {
    open, signIn, onclose, mark,
    kind = 'Sign in', title = 'Sign in to make changes',
    why = 'Changes need your access token, so no other web page can make them for you.',
    fieldLabel = 'Paste your access token', hint = 'It is never stored in the address.',
    emptyError = 'Paste the token first.',
    successTitle = 'Signed in', successWhy = 'Finishing what you started.', successDetail = '', pendingWait = 'Waiting for an answer',
    notNowLabel = 'Not now', signInLabel = 'Sign in', checkingLabel = 'Checking...', showLabel = 'Show the token',
    notice = null, fieldName = 'token',
    errorFor = (e: unknown) => ((e as { status?: number }).status === 401 ? 'That token was not right. Check it and paste it again.' : `The sign-in was not accepted: ${(e as Error).message}.`),
  }: {
    open: boolean; signIn: (token: string) => Promise<unknown>; onclose: (ok: boolean) => void; mark?: Snippet;
    kind?: string; title?: string; why?: string; fieldLabel?: string; hint?: string; emptyError?: string;
    successTitle?: string; successWhy?: string; successDetail?: string; pendingWait?: string; errorFor?: (e: unknown) => string;
    notNowLabel?: string; signInLabel?: string; checkingLabel?: string; showLabel?: string;
    /** A reason shown as an alert when the dialog opens (a refused token). It stays until the operator types. */
    notice?: string | null; fieldName?: string;
  } = $props();

  const desk = new MediaQuery('(width >= 1024px)', true);
  const uid = $props.id();
  let value = $state('');
  let shown = $state(false);
  let phase = $state<'open' | 'pending' | 'error' | 'success'>('open');
  let error = $state<string | null>(null);
  let errors = $state(0);
  let input = $state<HTMLInputElement | null>(null);
  let box = $state<HTMLElement | null>(null);
  let form = $state<HTMLFormElement | null>(null);
  let keepH = $state<number | null>(null);
  let shaking = $state(false);

  const art = $derived(phase === 'success' ? 'success' : phase === 'pending' ? 'pending' : phase === 'error' && !value ? 'error' : value ? 'typing' : phase === 'error' ? 'error' : 'idle');
  const held = $derived(phase === 'pending' || phase === 'success');

  $effect(() => { if (open) return ui.block(); });
  // A native modal dialog, so it opens in the top layer over any other dialog (a confirm whose write needs the sign-in).
  let dlg = $state<HTMLDialogElement | null>(null);
  $effect(() => {
    if (!dlg) return;
    if (open && !dlg.open) { dlg.showModal(); queueMicrotask(() => input?.focus()); }
    else if (!open && dlg.open) dlg.close();
  });
  const shownError = $derived(error ?? (phase === 'open' && !value ? notice : null));

  function close(ok: boolean) {
    value = ''; shown = false; error = null; phase = 'open'; shaking = false; keepH = null;
    onclose(ok);
  }
  function shake() { shaking = false; void tick().then(() => { void box?.offsetWidth; shaking = true; }); }
  function fail(msg: string) { error = msg; phase = 'error'; errors += 1; shake(); queueMicrotask(() => input?.focus()); }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    if (held) return;
    const token = value.trim();
    if (!token) { fail(emptyError); return; }
    phase = 'pending'; error = null;
    try { await signIn(token); } catch (err) { value = ''; fail(errorFor(err)); return; }
    value = '';
    keepH = form?.offsetHeight ?? null;
    phase = 'success';
    setTimeout(() => close(true), motion.reduced ? 450 : 1100);
  }
  function notNow() { if (!held) close(false); }
</script>

<dialog bind:this={dlg} class="signin" data-dialog="sign-in" data-component="SignInDialog" data-phase={phase} data-hand={desk.current ? undefined : 'true'} data-motion="enter" aria-labelledby="{uid}-title" aria-describedby="{uid}-why"
      oncancel={(e) => { e.preventDefault(); notNow(); }}>
      <div class="stage" aria-hidden="true"><SignInArt state={art} {errors} /></div>
      <form class="main" bind:this={form} onsubmit={submit} novalidate style:min-height={keepH ? `${keepH}px` : undefined}>
        {#if mark}<div class="mark">{@render mark()}</div>{/if}
        <p class="t-label kind"><Glyph name={phase === 'success' ? 'lock-open' : 'lock'} />{phase === 'success' ? successTitle : kind}</p>
        <h2 class="t-heading title" id="{uid}-title">{phase === 'success' ? successTitle : title}</h2>
        <p class="t-body why" id="{uid}-why">{phase === 'success' ? successWhy : why}</p>

        <div class="field" data-invalid={shownError ? 'true' : undefined} hidden={phase === 'success'}>
          <label class="t-body lab" for="{uid}-token">{fieldLabel}</label>
          <div class="box" bind:this={box} data-shake={shaking ? 'true' : undefined}>
            <Glyph name="lock" />
            <input bind:this={input} bind:value id="{uid}-token" name={fieldName} class="t-data" type={shown ? 'text' : 'password'}
              autocomplete="off" autocapitalize="off" spellcheck="false" data-1p-ignore data-lpignore="true"
              aria-invalid={shownError ? 'true' : undefined} aria-describedby="{uid}-hint{shownError ? ` ${uid}-err` : ''}" readonly={held}
              oninput={() => { if (phase === 'error') { phase = 'open'; } }} />
            <button type="button" class="peek" aria-pressed={shown} aria-label={showLabel}
              onclick={() => { shown = !shown; input?.focus(); }}><Glyph name={shown ? 'eye-off' : 'eye'} /></button>
          </div>
          <p class="hint t-caption" id="{uid}-hint">{hint}</p>
          {#if shownError}<p class="err t-caption" id="{uid}-err" role="alert"><Glyph name="circle-alert" />{shownError}</p>{/if}
        </div>
        <div class="done" role="status" hidden={phase !== 'success'}>
          {#if phase === 'success'}
            <span class="seal"><Glyph name="lock-open" size={20} /></span>
            <span class="t-secondary"><strong>{successTitle}</strong>{#if successDetail}<br /><span class="muted">{successDetail}</span>{/if}</span>
          {/if}
        </div>

        <div class="buttons" hidden={phase === 'success'}>
          <Button size={desk.current ? 'md' : 'lg'} variant="neutral" data-role="back-out" unavailable={phase === 'pending' ? pendingWait : undefined} onclick={notNow}>{notNowLabel}</Button>
          <Button type="submit" size={desk.current ? 'md' : 'lg'} variant="primary" allowWhilePaused data-role="confirm" pending={phase === 'pending'} pendingLabel={checkingLabel}>{signInLabel}</Button>
        </div>
      </form>
</dialog>

<style>
  :global(.signin::backdrop) { background: var(--scrim); animation: dim-in var(--motion-dim) var(--ease-enter) both; }
  :global(.signin:not([open])) { display: none; }
  :global(.signin) {
    position: fixed; inset: auto; margin: 0; padding: 0; color: var(--fg); left: 50%; top: 16vh; transform: translateX(-50%); width: min(620px, calc(100vw - 32px)); max-width: none; max-height: none;
    display: grid; grid-template-columns: 220px minmax(0, 1fr); overflow: hidden;
    border-radius: var(--radius-card, var(--radius-lg)); border: 1px solid var(--border-subtle); background: var(--bg-popover); box-shadow: var(--shadow-dialog, var(--shadow-ambient));
    animation: dialog-in var(--motion-enter) var(--ease-enter) both;
  }
  .stage { background: var(--bg-subtle); border-right: 1px solid var(--border-subtle); display: grid; place-items: center; padding: var(--size-4) var(--size-3); min-height: 240px; overflow: hidden; }
  .stage > :global(*) { width: 196px; height: 184px; }
  .mark { display: flex; align-items: center; gap: var(--size-2); margin-bottom: var(--size-1); font-weight: 500; }
  .main { display: grid; gap: var(--size-2); padding: var(--size-6) var(--size-6) var(--size-5); align-content: start; min-width: 0; }
  .kind { display: inline-flex; align-items: center; gap: 6px; color: var(--fg-muted); }
  :global(.signin[data-phase="success"]) .kind { color: var(--fg-success); }
  :global(.signin .title) { margin: 0; }
  :global(.signin .why) { color: var(--fg-muted); margin: 0; max-width: 46ch; }
  .field { display: grid; gap: 6px; margin-top: var(--size-2); }
  .field[hidden], .buttons[hidden] { display: none; }
  .lab { color: var(--fg); font-weight: 500; }
  .box { display: flex; align-items: center; gap: var(--size-2); height: var(--control-field); padding: 0 2px 0 10px; border: 1px solid var(--border); border-radius: var(--radius-control, var(--radius-md)); background: var(--bg-surface, var(--bg-app)); color: var(--fg-muted); box-shadow: var(--shadow-xs); }
  .box:focus-within { border-color: var(--border-hover); outline: 2px solid var(--ring); outline-offset: 2px; }
  .field[data-invalid="true"] .box { border-color: var(--border-danger); background: var(--bg-danger-subtle); }
  input { flex: 1; min-width: 0; height: 100%; border: 0; background: transparent; color: var(--fg); font-family: var(--font-code); outline: none; }
  input::placeholder { color: var(--fg-muted); }
  .peek { display: grid; place-items: center; width: var(--control-sm); height: var(--control-sm); border-radius: calc(var(--radius-control, var(--radius-md)) - 2px); color: var(--fg-muted); cursor: pointer; flex: none; }
  @media (hover: hover) { .peek:hover { color: var(--fg); background: var(--bg-element-hover); } }
  .peek:focus-visible { outline: 2px solid var(--ring); outline-offset: 1px; }
  .hint { color: var(--fg-muted); margin: 0; }
  .err { display: flex; align-items: flex-start; gap: 6px; color: var(--fg-danger); margin: 0; }
  .done { display: flex; align-items: center; gap: var(--size-3); margin-top: var(--size-3); padding: var(--size-3); border-radius: var(--radius-control, var(--radius-md)); background: var(--bg-success-subtle); color: var(--fg); }
  .done[hidden] { display: none; }
  .done strong { font-weight: 500; }
  .done .muted { color: var(--fg-muted); }
  .seal { display: grid; place-items: center; width: 36px; height: 36px; border-radius: var(--radius-pill); background: var(--bg-surface, var(--bg-app)); color: var(--fg-success); flex: none; }
  .buttons { display: flex; justify-content: flex-end; gap: var(--size-2); margin-top: var(--size-3); }

  /* Hand: a bottom sheet, with the picture above the words and large targets stacked, with Sign in on top. */
  :global(.signin[data-hand="true"]) {
    top: auto; bottom: 0; left: 0; transform: none; width: 100%; grid-template-columns: minmax(0, 1fr);
    border-radius: var(--radius-lg) var(--radius-lg) 0 0; padding-bottom: env(safe-area-inset-bottom);
    max-height: 92dvh; overflow-y: auto; animation-name: signin-sheet-in; animation-duration: 280ms; animation-timing-function: var(--ease-studio);
  }
  :global(.signin[data-hand="true"]) .stage { border-right: 0; border-bottom: 1px solid var(--border-subtle); min-height: 0; height: 144px; padding: var(--size-2); }
  :global(.signin[data-hand="true"]) .stage > :global(*) { width: 150px; height: 128px; }
  :global(.signin[data-hand="true"]) .box { height: var(--control-lg); }
  :global(.signin[data-hand="true"]) .peek { width: var(--control-md); height: var(--control-md); }
  :global(.signin[data-hand="true"]) .buttons { flex-direction: column-reverse; }
  :global(.signin[data-hand="true"]) .buttons :global(.btn) { width: 100%; }

  @media (prefers-reduced-motion: no-preference) {
    .box[data-shake="true"] { animation: signin-shake 360ms var(--ease-out) both; }
  }
  @keyframes -global-signin-shake { 0%, 100% { translate: 0 0; } 18% { translate: -6px 0; } 40% { translate: 5px 0; } 62% { translate: -3px 0; } 82% { translate: 2px 0; } }
  @keyframes -global-signin-sheet-in { from { opacity: 0; } to { opacity: 1; } }
  @media (prefers-reduced-motion: no-preference) {
    @keyframes -global-signin-sheet-in { from { opacity: 0; translate: 0 24px; } to { opacity: 1; translate: none; } }
  }
</style>
