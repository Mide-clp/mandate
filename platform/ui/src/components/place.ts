/**
 * Where a crypto asset lives, as the core serves it on watchlist rows and book positions (`place`, core/internal/identity
 * place.go): its chain, "Native coin" for a layer 1's own coin, or "Chain not known"; and for a token its contract or
 * mint address with the chain's explorer (shared by platform/ui, decision D23). The core never guesses: an unknown chain stays "Chain not known".
 */
/** Only an http or https URL becomes an href. */
export const safeHref = (u: string | undefined | null) => (u && /^https?:\/\/[^\s]+$/i.test(u) ? u : null);

export type AssetPlace = {
  chain?: string; label: string; known: boolean; native?: boolean; native_of?: string;
  address?: string; short?: string; address_kind?: 'mint' | 'contract';
  explorer?: { kind: string; label: string; url: string }; source?: string;
};

/** The short words for a kicker: Solana, Ethereum, Native coin, Chain not known. */
export const placeWord = (p: AssetPlace | null | undefined): string => (p ? p.label : '');

/** The full words, for a label read aloud or a title: "the native coin of Bitcoin", "on Base", "chain not known". */
export function placeSentence(p: AssetPlace | null | undefined): string {
  if (!p) return '';
  if (p.native) return p.native_of ? `the native coin of ${p.native_of}` : 'a native coin';
  if (!p.known) return 'chain not known';
  return `on ${p.label}`;
}

/** What the address is called: a mint on Solana, a contract elsewhere. */
export const addressWord = (p: Pick<AssetPlace, 'address_kind'>): string => (p.address_kind === 'mint' ? 'Mint' : 'Contract');

/** The explorer link, only when it is http or https. */
export const explorerHref = (p: AssetPlace | null | undefined): string | null => safeHref(p?.explorer?.url);

/** A short form of an address when the core did not send one: both ends kept. */
export const shortAddress = (a: string): string => (a.length > 14 ? `${a.slice(0, 6)}...${a.slice(-4)}` : a);
