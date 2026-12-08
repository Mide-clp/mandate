<script lang="ts" module>
  export const meta = { title: 'WalletSignIn', group: 'Shell', note: 'a signed message, no wallet library, no private key' };
</script>
<script lang="ts">
  import { BlockHead, WalletSignIn } from '../src';
  // A fictional placeholder address. The callbacks are substitutes for the wallet adapter and server of an app.
  const ADDR = 'ExampLeWa11etAddressPlaceho1derXXXXXXXXXXXX';
  const wait = <T,>(v: T, ms = 400) => new Promise<T>((r) => setTimeout(() => r(v), ms));
  const fail = (e: Error, ms = 400) => new Promise<never>((_, no) => setTimeout(() => no(e), ms));
  const nonce = () => wait({ message: 'Sign in to Example Desk. Nonce: 0000-0000. Expires in 5 minutes.' });
  const sign = () => wait(new Uint8Array(64));
  let signedOutTimes = $state(0);
</script>

<BlockHead label="Signs in" meta="connect, message, signature, check" />
<div class="row">
  <WalletSignIn connect={() => wait(ADDR)} fetchNonce={nonce} signMessage={sign} verify={() => wait(undefined)} onsignout={() => { signedOutTimes += 1; }} />
</div>
<BlockHead label="The user says no in the wallet" meta="cancelled, not an error" />
<div class="row">
  <WalletSignIn connect={() => wait(ADDR)} fetchNonce={nonce} signMessage={() => fail(Object.assign(new Error('User rejected the request'), { code: 4001 }))} verify={() => wait(undefined)} />
</div>
<BlockHead label="The server refuses the signature" meta="error with Try again" />
<div class="row">
  <WalletSignIn connect={() => wait(ADDR)} fetchNonce={nonce} signMessage={sign} verify={() => fail(new Error('the message has expired'))} />
</div>
<BlockHead label="Already signed in" meta="a known address" />
<div class="row">
  <WalletSignIn address={ADDR} connect={() => wait(ADDR)} fetchNonce={nonce} signMessage={sign} verify={() => wait(undefined)} onsignout={() => { signedOutTimes += 1; }} />
  {#if signedOutTimes}<p class="t-secondary">Signed out {signedOutTimes} time(s).</p>{/if}
</div>

<style>
  .row { display: flex; flex-wrap: wrap; gap: var(--size-4); align-items: start; margin: var(--size-3) 0 var(--size-8); }
</style>
