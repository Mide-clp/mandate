// copy-lint-ignore-file: drawing words that no Long Tail app shows yet.
/**
 * The pictures of the Guide: each small drawing outside the film (the page pictures of the tour, and the topic icons
 * and term pictures of the glossary), by name.
 * Each has the view that frames it, and the short title that a screen reader says if the picture is alone.
 * Pic.svelte composes each one from the same things (kit/things) and the same cast (cast.ts) as the workshop of the film.
 * Thus a jar, a dial or the devil's advocate looks the same in each drawing of the Guide.
 */
export type PicName =
  | 'home' | 'live' | 'research' | 'watchlist' | 'portfolio' | 'money' | 'tune' | 'subject' | 'bundle' | 'run' | 'candidates' | 'evidence' | 'tape' | 'ops'
  | 'coin-new' | 'coin' | 'coin-bad' | 'magnifier' | 'arch' | 'answers' | 'easel' | 'jar' | 'certificate' | 'monitor'
  | 'mast' | 'kiosk' | 'researchers' | 'p-project' | 'p-wallet' | 'p-social' | 'p-market' | 'p-devil' | 'p-reviewer'
  | 'claim-struck' | 'claim' | 'report' | 'dial' | 'chance' | 'clipboard' | 'desk' | 'a-watch' | 'a-reject' | 'a-later'
  | 'binoculars' | 'board' | 'print' | 'ai-on' | 'ai-off' | 'stop' | 'receipt'
  | 'signoff' | 'controls' | 'themes';

/** The [x, y, w, h] of the frame of each picture, in the units of the drawing. */
export const VIEW: Record<PicName, [number, number, number, number]> = {
  home: [-135, -132, 323, 222], live: [-140, -130, 280, 196], research: [-157, -128, 325, 224], watchlist: [-207, -201, 419, 289],
  portfolio: [-162, -129, 323, 223], money: [-161, -128, 323, 222], tune: [-172, -125, 345, 238], subject: [-161, -120, 323, 222],
  bundle: [-174, -153, 349, 241], run: [-173, -139, 346, 239], candidates: [-209, -195, 417, 288], evidence: [-173, -147, 356, 245],
  tape: [-142, -61, 255, 176], ops: [-161, -128, 323, 222],
  'coin-new': [-35, -44, 68, 68], coin: [-35, -44, 68, 68], 'coin-bad': [-35, -44, 68, 68], magnifier: [-38, -49, 84, 84],
  arch: [-89, -125, 178, 178], answers: [-72, -89, 161, 161], easel: [-70, -100, 140, 140], jar: [-76, -111, 158, 158],
  certificate: [-45, -65, 99, 99], monitor: [-81, -93, 125, 125], mast: [-93, -154, 200, 200], kiosk: [-90, -114, 180, 180],
  researchers: [-88, -186, 176, 68], 'p-project': [-34, -170, 68, 68], 'p-wallet': [-34, -170, 68, 68], 'p-social': [-34, -170, 68, 68],
  'p-market': [-34, -170, 68, 68], 'p-devil': [-34, -176, 68, 68], 'p-reviewer': [-34, -170, 68, 68],
  'claim-struck': [-53, -91, 121, 121], claim: [-53, -91, 121, 121], report: [-63, -59, 127, 127], dial: [-64, -110, 147, 147],
  chance: [-53, -88, 122, 122], clipboard: [-38, -70, 85, 85], desk: [-128, -150, 256, 256], 'a-watch': [-42, -62, 84, 84],
  'a-reject': [-42, -62, 84, 84], 'a-later': [-42, -62, 84, 84], binoculars: [-58, -81, 116, 116], board: [-142, -201, 289, 289],
  signoff: [-150, -118, 300, 207], controls: [-160, -128, 323, 222], themes: [-160, -150, 323, 222],
  print: [-90, -93, 179, 179], 'ai-on': [-82, -97, 165, 165], 'ai-off': [-82, -97, 165, 165], stop: [-66, -75, 132, 132], receipt: [-142, -100, 255, 255],
};

export const TITLE: Record<PicName, string> = {
  home: 'Your desk, with the case and the three answers', live: 'A screen with a live line, fed by the AI services', research: 'A filing cabinet beside the evidence dial',
  watchlist: 'Binoculars before a board of the coins you follow', portfolio: 'A printer printing a paper trade beside a filing cabinet', money: 'The budget jar and the bill check',
  tune: 'The AI switches and the stop button', subject: 'A coin on its turntable beside its report', bundle: 'Researchers round the coin, the devil\'s advocate on a red box',
  run: 'A researcher at a laptop beside the list of steps it took', candidates: 'The data sources\' mast and the listing machine', evidence: 'The claims board, one claim held and one struck',
  tape: 'A long receipt of logged lines', ops: 'A server rack with its status lamps and a spanner',
  'coin-new': 'A new coin', coin: 'A coin', 'coin-bad': 'A coin that failed a check', magnifier: 'A magnifier over a coin', arch: 'The safety arch',
  answers: 'Watch, Reject and Not now', easel: 'A price chart', jar: 'The budget jar', certificate: 'A paper certificate', monitor: 'A screen',
  mast: 'The data sources\' mast', kiosk: 'The quick screen', researchers: 'The four researchers', 'p-project': 'The project researcher',
  'p-wallet': 'The wallet data researcher', 'p-social': 'The social media researcher', 'p-market': 'The market story researcher',
  'p-devil': 'The devil\'s advocate', 'p-reviewer': 'The final reviewer', 'claim-struck': 'A claim struck out', claim: 'A claim that holds up',
  report: 'A report', dial: 'The evidence dial', chance: 'Six lamps lit out of ten', clipboard: 'A clipboard of checks', desk: 'Your desk',
  'a-watch': 'Watch', 'a-reject': 'Reject', 'a-later': 'Not now', binoculars: 'Binoculars', board: 'The watch board', print: 'The paper portfolio',
  'ai-on': 'An AI service on', 'ai-off': 'An AI service paused', stop: 'Stop everything', receipt: 'The activity log',
  signoff: 'An idea waiting at the approvals post', controls: 'The step switches and Pause everything', themes: 'A board of coins tied by a red string, one breaking out',
};
