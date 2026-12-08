/**
 * The shared components. Props are typed at the boundary. Nothing here reads the API of an app.
 * App state comes through context/ (ui, clock, glossary). Each app writes it from its own stores.
 */
export { default as Glyph, type GlyphName } from './Glyph.svelte';
export { default as Kbd } from './Kbd.svelte';
export { default as Tip } from './tips/Tip.svelte';
export { default as InfoTip } from './tips/InfoTip.svelte';
export { default as Button } from './Button.svelte';
export { default as Chip } from './Chip.svelte';
export { default as StatusLozenge, type Status } from './StatusLozenge.svelte';
export { default as Sheet, type SheetColumn } from './Sheet.svelte';
export { default as Inspector } from './Inspector.svelte';
export { default as ConfirmDialog } from './ConfirmDialog.svelte';
export { default as Menu, type MenuEntry } from './Menu.svelte';
export { default as UiProvider } from './UiProvider.svelte';
export { share as rateShare, wilson, pct as ratePct, stateOf as rateState, dayWords, MIN_SAMPLE, type Share as RateShare, type RateState } from './rate';
export { type AssetPlace, placeWord, placeSentence, addressWord, explorerHref, shortAddress, safeHref } from './place';
export { default as Attribution, attributionHref, attributionText, type AttributionSource, type AttributionWords } from './Attribution.svelte';
