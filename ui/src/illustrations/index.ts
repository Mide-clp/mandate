/**
 * Drawn scenes and the isometric kit. Each drawing is aria-hidden. A caption next to it gives the meaning.
 * Kit parts are also available by deep path, for example @platform/ui/illustrations/kit/Frame.svelte.
 * Drawing rules:
 *   two or three --illo-* ramps in each drawing;
 *   one light, from the top left;
 *   no <text> in the SVG;
 *   Night is the same drawing with different light (kit/palette.css, which Frame imports).
 */
export { default as FirstRun } from './FirstRun.svelte';
export { default as EmptyScene } from './EmptyScene.svelte';

// Geometry and helpers of the kit.
export { P, pts, at, LEFT, RIGHT, TOP, rect, ngon, octo, type Pt } from './kit/iso';
export { inset, hull, star, sparkle, bubble } from './kit/shapes';
export { cast, type Look, type Role } from './kit/cast';
export { VIEW as PIC_VIEW, TITLE as PIC_TITLE, type PicName } from './kit/pics';
/** The workshop layout of the research Guide (stations, belts, stops, cameras). An app that draws its own world gives its own layout. */
export * as world from './kit/world';

// Building blocks.
export { default as Arm } from './kit/Arm.svelte';
export { default as KitBelt } from './kit/Belt.svelte';
export { default as KitBox } from './kit/Box.svelte';
export { default as Coin } from './kit/Coin.svelte';
export { default as KitFrame } from './kit/Frame.svelte';
export { default as HeroScene } from './kit/HeroScene.svelte';
export { default as Person } from './kit/Person.svelte';
export { default as Pic } from './kit/Pic.svelte';
export { default as Prism } from './kit/Prism.svelte';
export { default as Tube } from './kit/Tube.svelte';
export { default as World } from './kit/World.svelte';

// Things.
export { default as Answer } from './kit/things/Answer.svelte';
export { default as Arch } from './kit/things/Arch.svelte';
export { default as Bin } from './kit/things/Bin.svelte';
export { default as Binoculars } from './kit/things/Binoculars.svelte';
export { default as BlockTable } from './kit/things/BlockTable.svelte';
export { default as Cabinet } from './kit/things/Cabinet.svelte';
export { default as Certificate } from './kit/things/Certificate.svelte';
export { default as Chance } from './kit/things/Chance.svelte';
export { default as Claim } from './kit/things/Claim.svelte';
export { default as Clipboard } from './kit/things/Clipboard.svelte';
export { default as Cup } from './kit/things/Cup.svelte';
export { default as Dial } from './kit/things/Dial.svelte';
export { default as Easel } from './kit/things/Easel.svelte';
export { default as EvidenceBoard } from './kit/things/EvidenceBoard.svelte';
export { default as Hopper } from './kit/things/Hopper.svelte';
export { default as Jar } from './kit/things/Jar.svelte';
export { default as Kiosk } from './kit/things/Kiosk.svelte';
export { default as LaptopDesk } from './kit/things/LaptopDesk.svelte';
export { default as Lens } from './kit/things/Lens.svelte';
export { default as Mast } from './kit/things/Mast.svelte';
export { default as Monitor } from './kit/things/Monitor.svelte';
export { default as OfficeDesk } from './kit/things/OfficeDesk.svelte';
export { default as Plant } from './kit/things/Plant.svelte';
export { default as PrintTable } from './kit/things/PrintTable.svelte';
export { default as Receipt } from './kit/things/Receipt.svelte';
export { default as Report } from './kit/things/Report.svelte';
export { default as ServerRack } from './kit/things/ServerRack.svelte';
export { default as SignoffGate } from './kit/things/SignoffGate.svelte';
export { default as SkySign } from './kit/things/SkySign.svelte';
export { default as StepsBoard } from './kit/things/StepsBoard.svelte';
export { default as StopButton } from './kit/things/StopButton.svelte';
export { default as SwitchPanel } from './kit/things/SwitchPanel.svelte';
export { default as Turntable } from './kit/things/Turntable.svelte';
export { default as WatchBoard } from './kit/things/WatchBoard.svelte';

// Stations of the workshop of the research Guide.
export { default as CheckpointStation } from './kit/stations/Checkpoint.svelte';
export { default as DeckStation } from './kit/stations/Deck.svelte';
export { default as DockStation } from './kit/stations/Dock.svelte';
export { default as HubStation } from './kit/stations/Hub.svelte';
export { default as OfficeStation } from './kit/stations/Office.svelte';
export { default as RatingStation } from './kit/stations/Rating.svelte';
export { default as WatchStation } from './kit/stations/Watch.svelte';
export { default as SignInArt } from './SignInArt.svelte';
