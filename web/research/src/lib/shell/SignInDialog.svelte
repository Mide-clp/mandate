<!--
  SignInDialog: the one sign-in, mounted once in the layout and opened by session.requestSignIn() (a write from a
  signed-out browser, a 401, the top bar lock or Settings). It replaces the browser's own token prompt. Anatomy (forms
  and dialog skills): the picture (SignInArt) beside the words on desk and above them on hand; the kind label, the
  title, one plain sentence of why; one masked token field with a show and hide toggle and a monospace hint of where
  the token lives; an error line in the field's own place; then Not now (quiet) and Sign in (primary pill with the
  arrow orb). Enter in the field signs in. Pending: Checking..., Escape and Not now held. Success: the lock opens, the
  title says until when, and after a beat the dialog closes and the waiting write goes ahead (its own toast follows).
  Not now, Escape: the write is not sent and fetch toasts "Not signed in: nothing was changed." Outside clicks never
  close it. Focus goes to the field at open and back to where it was at close (Bits). Hand: a bottom sheet, lg buttons
  stacked with Sign in on top. It may open over a ConfirmDialog whose confirm started the write: the one exception to
  "a dialog never opens a dialog", because the confirm cannot finish without it, and closing it returns there.
  The token is sent once to POST /api/session and dropped from memory; it is never stored in the page.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { Dialog } from 'bits-ui';
  import { MediaQuery } from 'svelte/reactivity';
  import Button from '#lib/components/Button.svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  import SignInArt from './SignInArt.svelte';
  import { session, untilText } from '#lib/api/session.svelte';
  import { motion } from '#lib/motion.svelte';
  import { shortcuts } from '#lib/nav/shortcuts.svelte';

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
  /** The form's height when it succeeded, kept so the dialog does not jump while the lock opens. */
  let keepH = $state<number | null>(null);

  const art = $derived(phase === 'success' ? 'success' : phase === 'pending' ? 'pending' : phase === 'error' && !value ? 'error' : value ? 'typing' : phase === 'error' ? 'error' : 'idle');
  const held = $derived(phase === 'pending' || phase === 'success');

  // Single-key shortcuts are off while it is open.
  $effect(() => { if (session.asking) return shortcuts.block(); });

  /** Ends the dialog: the waiting writes go ahead (true) or give up (false), and nothing typed is kept. */
  function close(ok: boolean) {
    value = ''; shown = false; error = null; phase = 'open'; shaking = false; keepH = null;
    session.settle(ok);
  }

  let shaking = $state(false);
  /** Replays the field's shake: off, one layout read so the keyframe restarts, on. */
  function shake() {
    shaking = false;
    void tick().then(() => { void box?.offsetWidth; shaking = true; });
  }

  function fail(msg: string) {
    error = msg; phase = 'error'; errors += 1;
    shake();
    queueMicrotask(() => input?.focus());
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    if (held) return;
    const token = value.trim();
    if (!token) { fail('Paste the token first. It is the one line in secrets/core_token.'); return; }
    phase = 'pending'; error = null;
    try {
      await session.signIn(token);
    } catch (err) {
      const status = (err as { status?: number }).status;
      value = '';
      fail(status === 401 ? 'That token was not right. Check secrets/core_token.' : status === 429 ? `${(err as Error).message}.` : `Mandate did not accept the sign-in: ${(err as Error).message}.`);
      return;
    }
    value = '';
    keepH = form?.offsetHeight ?? null;
    phase = 'success';
    // Let the lock open before the dialog goes and the write continues.
    setTimeout(() => close(true), motion.reduced ? 450 : 1100);
  }

  function notNow() { if (!held) close(false); }
</script>

<Dialog.Root open={session.asking} onOpenChange={(o) => { if (!o) notNow(); }}>
  <Dialog.Portal>
    <Dialog.Overlay class="signin-scrim" />
    <Dialog.Content class="signin" data-dialog="sign-in" data-phase={phase} data-hand={desk.current ? undefined : 'true'} data-motion="enter exit"
      onInteractOutside={(e) => e.preventDefault()} onEscapeKeydown={(e) => { if (held) e.preventDefault(); }}
      onOpenAutoFocus={(e) => { e.preventDefault(); input?.focus(); }}>
      <div class="stage" aria-hidden="true"><SignInArt state={art} {errors} /></div>
      <form class="main" bind:this={form} onsubmit={submit} novalidate style:min-height={keepH ? `${keepH}px` : undefined}>
        <p class="t-label kind"><Glyph name={phase === 'success' ? 'lock-open' : 'lock'} />{phase === 'success' ? 'Signed in' : 'Sign in'}</p>
        <Dialog.Title class="t-heading title">{phase === 'success' ? 'Unlocked for 7 days' : 'Sign in to make changes'}</Dialog.Title>
        <Dialog.Description class="t-body why">
          {#if phase === 'success'}
            Finishing what you started.
          {:else}
            Changes need your Mandate API token, so no other web page can make them for you. Paste it once and this browser stays signed in for 7 days.
          {/if}
        </Dialog.Description>

        <div class="field" data-invalid={error ? 'true' : undefined} hidden={phase === 'success'}>
          <label class="t-secondary lab" for="{uid}-token">Paste the API token (secrets/core_token on this machine)</label>
          <div class="box" bind:this={box} data-shake={shaking ? 'true' : undefined}>
            <Glyph name="lock" />
            <input bind:this={input} bind:value id="{uid}-token" name="token" class="t-data" type={shown ? 'text' : 'password'}
              autocomplete="off" autocapitalize="off" spellcheck="false" data-1p-ignore data-lpignore="true"
              aria-invalid={error ? 'true' : undefined} aria-describedby="{uid}-hint{error ? ` ${uid}-err` : ''}" readonly={held}
              oninput={() => { if (phase === 'error') { phase = 'open'; } }} />
            <button type="button" class="peek" aria-pressed={shown} aria-label="Show the token"
              onclick={() => { shown = !shown; input?.focus(); }}><Glyph name={shown ? 'eye-off' : 'eye'} /></button>
          </div>
          <p class="hint t-caption" id="{uid}-hint">On this machine: <code>cat secrets/core_token</code>. It is never stored in the page.</p>
          {#if error}<p class="err t-caption" id="{uid}-err" role="alert"><Glyph name="circle-alert" />{error}</p>{/if}
        </div>
        <div class="done" role="status" hidden={phase !== 'success'}>
          {#if phase === 'success'}
            <span class="seal"><Glyph name="lock-open" size={20} /></span>
            <span class="t-secondary"><strong>Signed in until {untilText(session.expiresAt)}</strong><br /><span class="muted">Sign out any time in Settings, Connections.</span></span>
          {/if}
        </div>

        <div class="buttons" hidden={phase === 'success'}>
          <Button size={desk.current ? 'md' : 'lg'} variant="ghost" data-role="back-out" unavailable={phase === 'pending' ? 'Waiting for Mandate to answer' : undefined} onclick={notNow}>Not now</Button>
          <Button type="submit" size={desk.current ? 'md' : 'lg'} variant="primary" orb allowWhilePaused data-role="confirm" pending={phase === 'pending'} pendingLabel="Checking...">Sign in</Button>
        </div>
      </form>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>

<style>
  :global(.signin-scrim) { position: fixed; inset: 0; z-index: var(--z-dialog); backdrop-filter: blur(4px); animation: dim-in var(--motion-dim) var(--ease-enter) both; }
  :global(.signin-scrim::before) { content: ""; position: absolute; inset: 0; background: var(--bg-app); opacity: 0.72; }
  :global(.signin) {
    position: fixed; z-index: var(--z-dialog); left: 50%; top: 16vh; transform: translateX(-50%); width: min(620px, calc(100vw - 32px));
    display: grid; grid-template-columns: 220px minmax(0, 1fr); overflow: hidden;
    border-radius: var(--radius-lg); border: 1px solid var(--border-subtle); background: var(--bg-popover); box-shadow: var(--shadow-ambient);
    animation: dialog-in var(--motion-enter) var(--ease-enter) both;
  }
  .stage { background: var(--bg-subtle); border-right: 1px solid var(--border-subtle); display: grid; place-items: center; padding: var(--size-4) var(--size-3); min-height: 240px; overflow: hidden; }
  .stage > :global(*) { width: 196px; height: 184px; }
  .main { display: grid; gap: var(--size-2); padding: var(--space-inset); align-content: start; min-width: 0; }
  .kind { display: inline-flex; align-items: center; gap: 6px; color: var(--fg-muted); }
  :global(.signin[data-phase="success"]) .kind { color: var(--fg-success); }
  :global(.signin .title) { margin: 0; }
  :global(.signin .why) { color: var(--fg); margin: 0; max-width: 46ch; }
  .field { display: grid; gap: 6px; margin-top: var(--size-2); }
  .field[hidden], .buttons[hidden] { display: none; }
  .lab { color: var(--fg); font-weight: 500; }
  .box { display: flex; align-items: center; gap: var(--size-2); height: 40px; padding: 0 4px 0 var(--size-3); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg-muted); }
  .box:focus-within { border-color: var(--fg); outline: 2px solid var(--ring); outline-offset: 2px; }
  .field[data-invalid="true"] .box { border-color: var(--fg-danger); }
  input { flex: 1; min-width: 0; height: 100%; border: 0; background: transparent; color: var(--fg); font-family: var(--font-mono); outline: none; }
  input::placeholder { color: var(--fg-muted); }
  .peek { display: grid; place-items: center; width: 32px; height: 32px; border-radius: var(--radius-pill); color: var(--fg-muted); cursor: pointer; flex: none; }
  @media (hover: hover) { .peek:hover { color: var(--fg); background: var(--bg-element-hover); } }
  .peek:focus-visible { outline: 2px solid var(--ring); outline-offset: 1px; }
  .hint { color: var(--fg-muted); margin: 0; }
  code { font-family: var(--font-mono); color: var(--fg); background: var(--bg-element); padding: 1px 5px; border-radius: var(--radius-md); }
  .err { display: flex; align-items: flex-start; gap: 6px; color: var(--fg-danger); margin: 0; }
  .done { display: flex; align-items: center; gap: var(--size-3); margin-top: var(--size-3); padding: var(--size-3); border-radius: var(--radius-md); background: var(--bg-success-subtle); color: var(--fg); }
  .done[hidden] { display: none; }
  .done strong { font-weight: 500; }
  .done .muted { color: var(--fg-muted); }
  .seal { display: grid; place-items: center; width: 36px; height: 36px; border-radius: var(--radius-pill); background: var(--bg-app); color: var(--fg-success); flex: none; }
  .buttons { display: flex; justify-content: flex-end; gap: var(--size-2); margin-top: var(--size-3); }

  /* Hand: a bottom sheet, the picture above the words, large targets stacked with Sign in on top. */
  :global(.signin[data-hand="true"]) {
    top: auto; bottom: 0; left: 0; transform: none; width: 100%; grid-template-columns: minmax(0, 1fr);
    border-radius: var(--radius-lg) var(--radius-lg) 0 0; padding-bottom: env(safe-area-inset-bottom);
    max-height: 92dvh; overflow-y: auto; animation-name: signin-sheet-in; animation-duration: 280ms; animation-timing-function: var(--ease-studio);
  }
  :global(.signin[data-hand="true"]) .stage { border-right: 0; border-bottom: 1px solid var(--border-subtle); min-height: 0; height: 144px; padding: var(--size-2); }
  :global(.signin[data-hand="true"]) .stage > :global(*) { width: 150px; height: 128px; }
  :global(.signin[data-hand="true"]) .box { height: 44px; }
  :global(.signin[data-hand="true"]) .peek { width: 40px; height: 40px; }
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
