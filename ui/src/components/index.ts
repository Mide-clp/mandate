/**
 * The shared components (platform/ui). Props are typed at the boundary; nothing here reads an app's
 * API. App state comes through context/ (ui, clock, glossary), which each app writes from its own stores.
 */
export { default as Glyph, type GlyphName } from './Glyph.svelte';
export { default as Kbd } from './Kbd.svelte';
export { default as Tip } from './tips/Tip.svelte';
export { default as InfoPopover } from './tips/InfoPopover.svelte';
export { default as InfoTip } from './tips/InfoTip.svelte';
export { default as Button } from './Button.svelte';
export { default as RailButton } from './RailButton.svelte';
export { default as Chip } from './Chip.svelte';
export { default as StatusLozenge, type Status } from './StatusLozenge.svelte';
export { default as Skeleton } from './Skeleton.svelte';
export { default as Empty } from './Empty.svelte';
export { default as Sheet, type SheetColumn } from './Sheet.svelte';
export { default as Inspector } from './Inspector.svelte';
export { default as ConfirmDialog } from './ConfirmDialog.svelte';
export { default as Menu, type MenuEntry } from './Menu.svelte';
export { default as Term } from './Term.svelte';
export { default as BlockHead } from './BlockHead.svelte';
export { default as Columns } from './Columns.svelte';
export { default as UiProvider } from './UiProvider.svelte';
// Frame (increment 2)
export { default as Masthead } from './Masthead.svelte';
export { default as Lede } from './Lede.svelte';
export { default as SectionTabs, type SectionPage } from './SectionTabs.svelte';
export { default as Screen } from './Screen.svelte';
export { default as PageHeader, type Action } from './PageHeader.svelte';
export { default as Breadcrumbs, type Crumb } from './Breadcrumbs.svelte';
export { default as InkSection } from './InkSection.svelte';
export { default as OnThisPage, type PagePart } from './OnThisPage.svelte';
export { default as Ticker, type TickItem } from './Ticker.svelte';
export { default as SummaryBar } from './SummaryBar.svelte';
export { default as Termed } from './Termed.svelte';
export { setTipSlugs } from './term-claims.svelte';
export { jumpTo } from './jump';
export { default as RollingFigure } from './RollingFigure.svelte';
export { default as ThesisStamp } from './ThesisStamp.svelte';
export { default as ConditionGauge, type GaugeReading, type CondState } from './ConditionGauge.svelte';
export { default as EvidenceBalance } from './EvidenceBalance.svelte';
// Cards (increment 2)
export type { CostValue, CostAggregate, Note, NoteRow } from './types';
export { default as CostTip } from './tips/CostTip.svelte';
export { default as TileStrip, type Tile } from './TileStrip.svelte';
export { default as DeskNote } from './DeskNote.svelte';
export { default as PopCard } from './PopCard.svelte';
export { default as PositionCard, type CardMarks, type MarkState } from './PositionCard.svelte';
export { default as BookBar, type BookPart } from './BookBar.svelte';
// Gauges (increment 2)
export { default as ChanceMeter } from './ChanceMeter.svelte';
export { default as ScoreArc } from './ScoreArc.svelte';
export { default as ValueScale, type ValueAxis } from './ValueScale.svelte';
export { default as StageTallies, type TallyStage } from './StageTallies.svelte';
export { default as StageSwitch, type SwitchView } from './StageSwitch.svelte';
export { default as ExitLadder, type Rung } from './ExitLadder.svelte';
export { default as GainStory, type GainPart } from './GainStory.svelte';
// Status (increment 2)
export { default as RelativeTime } from './RelativeTime.svelte';
export { default as Rate } from './Rate.svelte';
export { default as RecordingSince } from './RecordingSince.svelte';
export { share as rateShare, wilson, pct as ratePct, stateOf as rateState, dayWords, MIN_SAMPLE, type Share as RateShare, type RateState } from './rate';
export { default as AddressRow } from './AddressRow.svelte';
export { default as ChainTag } from './ChainTag.svelte';
export { default as LabelChips } from './LabelChips.svelte';
export { type AssetPlace, placeWord, placeSentence, addressWord, explorerHref, shortAddress, safeHref } from './place';
// Forms and attribution 
export { default as Attribution, attributionHref, attributionText, type AttributionSource, type AttributionWords } from './Attribution.svelte';
export { default as CoinGeckoAttribution } from './CoinGeckoAttribution.svelte';
export { default as Checkbox } from './Checkbox.svelte';
export { default as ChoiceGroup, type Choice } from './ChoiceGroup.svelte';
export { default as TextField } from './TextField.svelte';
