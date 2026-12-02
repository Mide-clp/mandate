/**
 * The shared charts (platform/ui, decision D23): plain SVG, data in as plain arrays, words in as props (a formatter
 * where units differ). Each draws on first sight, prints its figures as text, is still under reduced motion and
 * never re-animates on refetch.
 */
export { default as Sparkline } from './Sparkline.svelte';
export { default as PriceSpark } from './PriceSpark.svelte';
export { default as PriceChart } from './PriceChart.svelte';
export { default as BookCurve } from './BookCurve.svelte';
export { default as EquityCurve } from './EquityCurve.svelte';
export { default as SpendGauge } from './SpendGauge.svelte';
export { default as Orbit } from './Orbit.svelte';
export { default as ShareBar } from './ShareBar.svelte';
export { default as Days14 } from './Days14.svelte';
export { default as Clippings } from './Clippings.svelte';
export { default as JobWaffle } from './JobWaffle.svelte';
export { default as ServicePipes } from './ServicePipes.svelte';
export { default as DayStrip } from './DayStrip.svelte';
export { default as FailureLine } from './FailureLine.svelte';
export { default as CauseBars } from './CauseBars.svelte';
export { default as ActorBars } from './ActorBars.svelte';
export { default as SessionDots } from './SessionDots.svelte';
export { default as BillTiles } from './BillTiles.svelte';
export { default as BudgetTube } from './BudgetTube.svelte';
export { default as StopLanes } from './StopLanes.svelte';
export { default as VersionStrata } from './VersionStrata.svelte';
export { default as Wire } from './Wire.svelte';
export { default as SessionTerminal } from './SessionTerminal.svelte';
export { default as Terminal } from './Terminal.svelte';
export { default as SignalChart } from './SignalChart.svelte';
export { default as SignalNote } from './SignalNote.svelte';
export { default as RunningStrip } from './RunningStrip.svelte';
export { default as ScenarioFan } from './ScenarioFan.svelte';
export { default as StepTrack } from './StepTrack.svelte';
export { default as BookStack } from './BookStack.svelte';
export { default as SpendChart } from './SpendChart.svelte';
export { default as ValueHeldChart } from './ValueHeldChart.svelte';
export { default as Funnel } from './Funnel.svelte';
export type { WireRow, SessionLine, TermLine } from './types';
export { drawnOnce, forgetDrawn } from './draw';
export { price, dollars, sol, pct, day, shortDay, clockTime } from './words';
