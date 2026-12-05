<!--
  SignInArt: the sign-in dialog's picture, drawn in the Guide kit (isometric, the --illo-* palette, so night is the
  same drawing re-lit): a steel padlock on a small sage platform with a brass key in its keyhole. It acts out the
  dialog: at rest the key sways a little (idle); while a token is in the field the key sits pushed in (typing); a wrong
  token jiggles it (error); while the core checks it holds still (pending); on success the key turns, the shackle lifts
  and swings open and the keyhole lights (success). Decorative: the dialog's words say the same.
  Motion is CSS keyed by data-state, inside prefers-reduced-motion: no-preference only; reduced motion keeps every
  state (the open shackle, the lit keyhole) and drops the movement.
  Props: state ('idle' | 'typing' | 'error' | 'pending' | 'success'), errors (bumped on each wrong token so the
  jiggle replays).
-->
<script lang="ts">
  import Frame from '#lib/screens/guide/kit/Frame.svelte';
  import Prism from '#lib/screens/guide/kit/Prism.svelte';
  import Box from '#lib/screens/guide/kit/Box.svelte';
  import { octo, LEFT, RIGHT, P, pts } from '#lib/screens/guide/kit/iso';
  import { sparkle } from '#lib/screens/guide/kit/shapes';

  let { state = 'idle', errors = 0 }: { state?: 'idle' | 'typing' | 'error' | 'pending' | 'success'; errors?: number } = $props();
</script>

<div class="art" data-component="SignInArt" data-state={state}>
  <Frame view={[-90, -118, 180, 168]} name="sign-in">
    {#snippet children(uid)}
      <!-- the warm glow that blooms behind the lock when it opens -->
      <ellipse class="lit glow-halo" cx="0" cy="-44" rx="58" ry="46" filter="url(#{uid}-blur)" />
      <Prism shape={octo(-42, -42, 84, 84, 16)} h={10} ramp="sg" band={5} bandClass="sg2" shadow={18} />
      <!-- a printed rule round the plinth's top, the console's hairline -->
      <polygon class="kl" stroke-width="1" opacity="0.5" points={pts(P(-27, -27, 10), P(27, -27, 10), P(27, 27, 10), P(-27, 27, 10))} />

      <!-- the shackle, in the lock's middle plane; it lifts and swings on success -->
      <g transform={LEFT(-19, 0, 50)}>
        <g class="shackle" data-k="shackle">
          <path class="sl3 ln" stroke-width="9" d="M4 8 V-12 a15 15 0 0 1 30 0 V8" />
          <path class="sl1 ln" stroke-width="3" opacity="0.9" d="M4 4 V-12 a15 15 0 0 1 30 0" />
        </g>
      </g>

      <Box x={-24} y={-10} z={10} w={48} d={20} h={40} ramp="sl" shadow={16}>
        {#snippet onLeft()}
          <!-- a riveted plate and the keyhole on the lit face -->
          <rect class="sl1" x="5" y="5" width="38" height="30" rx="4" opacity="0.35" />
          <circle class="ink" cx="9" cy="9" r="1.4" /><circle class="ink" cx="39" cy="9" r="1.4" />
          <circle class="ink" cx="9" cy="31" r="1.4" /><circle class="ink" cx="39" cy="31" r="1.4" />
          <path class="ink" d="M24 11 a4.5 4.5 0 0 1 2.4 8.3 L28 26 H20 L21.6 19.3 A4.5 4.5 0 0 1 24 11Z" />
          <path class="lit keyglow" d="M24 11 a4.5 4.5 0 0 1 2.4 8.3 L28 26 H20 L21.6 19.3 A4.5 4.5 0 0 1 24 11Z" />
        {/snippet}
      </Box>

      <!-- the brass key, standing out of the keyhole towards us (in the y-z plane) -->
      <g transform={RIGHT(0, 10, 31)}>
        {#key errors}
          <g class="key" data-k="key">
            <rect class="sa3" x="-19" y="-2.4" width="19" height="4.8" rx="1.2" />
            <rect class="sa1" x="-19" y="-2.4" width="19" height="1.6" rx="0.8" opacity="0.8" />
            <g class="bow" data-k="bow">
              <circle class="sa3" cx="-28" cy="0" r="11" />
              <circle class="sa2" cx="-28.6" cy="-0.6" r="9.6" />
              <circle class="sa1" cx="-30" cy="-2.4" r="6" opacity="0.65" />
              <circle class="ink hole" cx="-28" cy="0" r="3" opacity="0.55" />
            </g>
          </g>
        {/key}
      </g>

      <!-- sparkles that pop when it opens -->
      <g class="sparks">
        <path class="lit spark s1" d={sparkle(7)} transform="translate(44 -96)" />
        <path class="sa1 spark s2" d={sparkle(5)} transform="translate(-48 -78)" />
        <path class="lit spark s3" d={sparkle(4)} transform="translate(62 -60)" />
      </g>
    {/snippet}
  </Frame>
</div>

<style>
  .art { width: 100%; height: 100%; display: grid; }
  .art :global(.glow-halo) { opacity: 0; }
  .art :global(.keyglow) { opacity: 0; }
  .art :global(.spark) { opacity: 0; transform-box: fill-box; transform-origin: center; }
  .art :global(.hole) { opacity: 0.9; }
  .art :global(.key) { transform-box: fill-box; transform-origin: 100% 50%; transition: translate var(--motion-base) var(--ease-out); }
  .art :global(.bow) { transform-box: fill-box; transform-origin: center; }
  .art :global(.shackle) { transform-box: fill-box; transform-origin: 0% 100%; }

  /* States that hold without motion (reduced motion keeps them). */
  .art[data-state="success"] :global(.keyglow) { opacity: 0.95; }
  .art[data-state="success"] :global(.glow-halo) { opacity: 0.5; }
  .art[data-state="success"] :global(.shackle) { translate: 0 -10px; rotate: -18deg; }
  .art[data-state="success"] :global(.bow) { scale: 1 0.22; }
  .art[data-state="success"] :global(.spark) { opacity: 1; }

  @media (prefers-reduced-motion: no-preference) {
    /* Pushed into the keyhole while a token is in the field or being checked. */
    .art:is([data-state="typing"], [data-state="pending"], [data-state="success"]) :global(.key) { translate: 3px 0; }
    .art[data-state="idle"] :global(.bow) { animation: signin-key-sway 3600ms ease-in-out infinite alternate; }
    .art[data-state="error"] :global(.key) { animation: signin-key-jiggle 420ms var(--ease-out) both; }
    .art[data-state="success"] :global(.bow) { animation: signin-key-turn 280ms var(--ease-enter) both; }
    .art[data-state="success"] :global(.shackle) { animation: signin-shackle 640ms var(--ease-spring) 200ms both; }
    .art[data-state="success"] :global(.keyglow) { animation: signin-glow 600ms var(--ease-out) 160ms both; }
    .art[data-state="success"] :global(.glow-halo) { animation: signin-glow 800ms var(--ease-out) 320ms both; }
    .art[data-state="success"] :global(.spark) { animation: signin-spark 700ms var(--ease-spring) 520ms both; }
    .art[data-state="success"] :global(.s2) { animation-delay: 600ms; }
    .art[data-state="success"] :global(.s3) { animation-delay: 680ms; }
  }
  @keyframes -global-signin-key-sway { from { rotate: -3deg; } to { rotate: 3deg; } }
  @keyframes -global-signin-key-jiggle { 0%, 100% { rotate: 0deg; } 20% { rotate: -9deg; } 45% { rotate: 7deg; } 70% { rotate: -4deg; } }
  @keyframes -global-signin-key-turn { from { scale: 1 1; } to { scale: 1 0.22; } }
  @keyframes -global-signin-shackle { 0% { translate: 0 0; rotate: 0deg; } 45% { translate: 0 -10px; rotate: 0deg; } 100% { translate: 0 -10px; rotate: -18deg; } }
  @keyframes -global-signin-glow { from { opacity: 0; } }
  @keyframes -global-signin-spark { 0% { opacity: 0; scale: 0.2; } 60% { opacity: 1; scale: 1.15; } 100% { opacity: 1; scale: 1; } }
</style>
