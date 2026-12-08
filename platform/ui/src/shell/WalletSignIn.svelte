<!--
  WalletSignIn: how a user signs in to an app on the platform.
  Accounts are a Solana wallet and a signed message, never an app token.
  It uses no wallet library. The app gives four callbacks, and it keeps the wallet adapter, the nonce, the expiry and
  the cookie on its own side.
    connect()                              asks the wallet to connect; resolves to the address
    fetchNonce(address)                    asks the server of the app for the message to sign (nonce and expiry inside)
    signMessage(message)                   asks the wallet to sign it; resolves to the signature (bytes or encoded)
    verify(address, message, signature)    the server checks it and starts the session; rejects when it fails
  States (data-phase):
    idle: not connected.
    connecting: waits for the wallet.
    signing: gets the message, waits for the signature, then checks it. The line says which step.
    signed: signed in as a short address, with Sign out when onsignout is given.
    error: what went wrong, and Try again.
    cancelled: the user said no in the wallet. A calm line and Try again. It is not an error.
  Try again continues from the step that stopped, and it keeps a connected address.
  No field asks for a key, a seed phrase or a password. The wallet signs, and only the signature leaves it.
  A press while a step is pending does nothing. Status lines are announced politely. An error is announced as an alert.
  The look comes only from tokens (control.*, radius, border, fg, fg.muted, fg.success, fg.danger, bg.*, font.mono).
  Props: the four callbacks, address (bindable; give a known address to show signed), onsignedin(address),
  onsignout(), isCancel(err) (default: code 4001, or a name or message that says rejected, cancelled or denied), and
  the words: title, why, assurance, connectLabel, connectingText, nonceText, signingText, verifyingText, signedAs(short,
  address), signOutLabel, cancelledText, retryLabel, errorFor(err, step).
  Hooks: [data-component="WalletSignIn"][data-phase], [data-step].
-->
<script lang="ts" module>
  export type WalletStep = 'connect' | 'nonce' | 'sign' | 'verify';
</script>
<script lang="ts">
  import Button from '../components/Button.svelte';
  import Glyph from '../components/Glyph.svelte';
  import { shortAddress } from '../components/place';

  let {
    connect, fetchNonce, signMessage, verify, address = $bindable<string | null>(null), onsignedin, onsignout,
    isCancel = (e: unknown) => {
      const x = e as { code?: number; name?: string; message?: string } | null;
      return x?.code === 4001 || /reject|cancel|denied|declined/i.test(`${x?.name ?? ''} ${x?.message ?? ''}`);
    },
    title = 'Sign in with your wallet',
    why = 'Your wallet signs a short message to prove the address is yours.',
    assurance = 'Signing costs nothing and sends no transaction. We never ask for your private key or recovery phrase.',
    connectLabel = 'Connect a wallet', connectingText = 'Waiting for your wallet...', nonceText = 'Preparing the message...',
    signingText = 'Sign the message in your wallet.', verifyingText = 'Checking the signature...',
    signedAs = (short: string) => `Signed in as ${short}`, signOutLabel = 'Sign out',
    cancelledText = 'Sign-in cancelled. Nothing was signed.', retryLabel = 'Try again',
    errorFor = (e: unknown, step: WalletStep) => {
      const what = step === 'connect' ? 'The wallet did not connect' : step === 'nonce' ? 'The message to sign did not arrive'
        : step === 'sign' ? 'The wallet did not sign' : 'The signature was not accepted';
      const m = (e as Error | null)?.message;
      return m ? `${what}: ${m}.` : `${what}.`;
    },
  }: {
    connect: () => Promise<string>; fetchNonce: (address: string) => Promise<{ message: string }>;
    signMessage: (message: string) => Promise<Uint8Array | string>;
    verify: (address: string, message: string, signature: Uint8Array | string) => Promise<void>;
    address?: string | null; onsignedin?: (address: string) => void; onsignout?: () => void | Promise<void>; isCancel?: (e: unknown) => boolean;
    title?: string; why?: string; assurance?: string; connectLabel?: string; connectingText?: string; nonceText?: string; signingText?: string;
    verifyingText?: string; signedAs?: (short: string, address: string) => string; signOutLabel?: string; cancelledText?: string; retryLabel?: string;
    errorFor?: (e: unknown, step: WalletStep) => string;
  } = $props();

  const uid = $props.id();
  type Phase = 'idle' | 'connecting' | 'signing' | 'signed' | 'error' | 'cancelled';
  // A known address that is given shows signed at once. Anything else starts idle.
  let phase = $state<Phase>(address ? 'signed' : 'idle');
  let step = $state<WalletStep>('connect');
  let error = $state('');
  let candidate: string | null = null;
  const busy = $derived(phase === 'connecting' || phase === 'signing');
  const stepText = $derived(step === 'connect' ? connectingText : step === 'nonce' ? nonceText : step === 'sign' ? signingText : verifyingText);

  async function run() {
    if (busy) return;
    error = '';
    try {
      if (!candidate || step === 'connect') {
        step = 'connect'; phase = 'connecting';
        candidate = await connect();
        if (!candidate) throw new Error('no address');
      }
      phase = 'signing';
      step = 'nonce';
      const { message } = await fetchNonce(candidate);
      step = 'sign';
      const signature = await signMessage(message);
      step = 'verify';
      await verify(candidate, message, signature);
      address = candidate;
      phase = 'signed';
      onsignedin?.(candidate);
    } catch (e) {
      const failed = step;
      // A refused message or signature starts again from a new nonce. A refused connection starts again from the connection.
      if (step === 'verify' || step === 'sign') step = 'nonce';
      if (isCancel(e)) { phase = 'cancelled'; return; }
      error = errorFor(e, failed);
      phase = 'error';
    }
  }
  async function signOut() {
    await onsignout?.();
    address = null; candidate = null; step = 'connect'; phase = 'idle';
  }
</script>

<section class="wallet" data-component="WalletSignIn" data-phase={phase} data-step={step} aria-labelledby="{uid}-t">
  <p class="kind t-label"><Glyph name={phase === 'signed' ? 'lock-open' : 'lock'} />{title}</p>
  <h2 class="sr-only" id="{uid}-t">{title}</h2>

  {#if phase === 'signed' && address}
    <div class="done" role="status">
      <span class="seal" aria-hidden="true"><Glyph name="shield-check" size={20} /></span>
      <p class="t-body who"><span>{signedAs(shortAddress(address), address)}</span></p>
      {#if onsignout}<Button size="sm" variant="ghost" onclick={signOut}>{signOutLabel}</Button>{/if}
    </div>
  {:else}
    <p class="t-body why">{why}</p>
    <div class="act">
      {#if phase === 'error' || phase === 'cancelled'}
        <Button size="md" variant="primary" onclick={run}>{retryLabel}</Button>
      {:else}
        <Button size="md" variant="primary" pending={busy} pendingLabel={stepText} onclick={run}>{connectLabel}</Button>
      {/if}
    </div>
    <p class="line t-secondary" role="status" data-line>
      {#if busy}{stepText}{:else if phase === 'cancelled'}{cancelledText}{/if}
    </p>
    {#if phase === 'error'}<p class="err t-secondary" role="alert"><Glyph name="circle-alert" />{error}</p>{/if}
    <p class="assure t-caption"><Glyph name="shield-check" />{assurance}</p>
  {/if}
</section>

<style>
  .wallet { display: grid; gap: var(--size-3); max-width: var(--layout-empty); min-width: 0; padding: var(--size-5); border: 1px solid var(--card-border, var(--border-subtle)); border-radius: var(--radius-card, var(--radius-lg)); background: var(--card-bg, var(--bg-popover)); color: var(--fg); box-shadow: var(--shadow-card, none); }
  .kind { display: inline-flex; align-items: center; gap: 6px; margin: 0; color: var(--fg-muted); }
  .wallet[data-phase="signed"] .kind { color: var(--fg-success); }
  .why { margin: 0; }
  .act { display: flex; flex-wrap: wrap; gap: var(--size-2); }
  .line { margin: 0; min-height: var(--text-secondary-lh); color: var(--fg-muted); }
  .line:empty { display: none; }
  .err { display: flex; align-items: flex-start; gap: 6px; margin: 0; color: var(--fg-danger); }
  .assure { display: flex; align-items: flex-start; gap: 6px; margin: 0; padding-top: var(--size-2); border-top: 1px solid var(--border-subtle); color: var(--fg-muted); }
  .done { display: flex; align-items: center; gap: var(--size-3); padding: var(--size-3); border-radius: var(--radius-control, var(--radius-md)); background: var(--bg-success-subtle); }
  .seal { display: grid; place-items: center; flex: none; width: var(--control-md); height: var(--control-md); border-radius: var(--radius-pill); background: var(--bg-app); color: var(--fg-success); }
  .who { flex: 1; min-width: 0; margin: 0; overflow-wrap: anywhere; }
</style>
