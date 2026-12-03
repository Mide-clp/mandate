/** Console state the shared components read; each console writes it from its own stores (platform/ui, D23). */
export { ui } from './ui.svelte';
export { clock, ageText, hhmm, hhmmss, dateWords } from './clock.svelte';
export { glossary, setGlossary, termFor, slugOf, type GlossaryTerm } from './glossary.svelte';
export { help, setHelp, type HelpEntry, type HelpOptions } from './help.svelte';
export { keyLabel, keyParts, isMac, MOD } from './kbd';
export { formatUsd, usd8, estimateUsd, isFormatted } from './money';
