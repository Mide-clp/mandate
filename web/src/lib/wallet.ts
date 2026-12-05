// Browser wallets for sign-in, with no SDK: the Wallet Standard (how Phantom, Solflare, Backpack and others announce
// themselves to a page) and, for wallets that only inject a provider, their window object. Mandate asks a wallet for
// two things: to sign the sign-in message's text, and, when the person chooses "Sign in your wallet" on a prepared
// sale, to show that sale and, if they sign it, send it. Mandate never holds a key, never signs and never sends.

export type Wallet = {
  name: string;
  icon: string | null;
  /** Connects and returns the wallet's address (base58). */
  connect(): Promise<string>;
  /** Signs the message's UTF-8 bytes and returns the 64-byte signature. */
  signMessage(message: string): Promise<Uint8Array>;
  /** Shows the unsigned transaction in the wallet; if the person signs, the wallet sends it. Returns the signature
   *  (base58). Absent when the wallet cannot do this from a web page. */
  signAndSend?(tx: Uint8Array, chain: string): Promise<string>;
};

/** The wallets the design names, in its order. Others found in the browser are listed after them. */
export const KNOWN = ['Phantom', 'Solflare', 'Backpack'] as const;

type StdAccount = { address: string; publicKey: Uint8Array };
type StdWallet = {
  name: string;
  icon?: string;
  chains?: readonly string[];
  accounts: readonly StdAccount[];
  features: Record<string, any>;
};

const registered = new Set<StdWallet>();
let listening = false;

function listen() {
  if (listening || typeof window === 'undefined') return;
  listening = true;
  const api = { register: (...ws: StdWallet[]) => (ws.forEach((w) => registered.add(w)), () => ws.forEach((w) => registered.delete(w))) };
  window.addEventListener('wallet-standard:register-wallet', (e: Event) => {
    const cb = (e as CustomEvent).detail;
    if (typeof cb === 'function') cb(api);
  });
  try {
    window.dispatchEvent(new CustomEvent('wallet-standard:app-ready', { detail: api }));
  } catch {
    /* an old browser without CustomEvent detail: only injected providers are found */
  }
}

function fromStandard(w: StdWallet): Wallet | null {
  const connect = w.features['standard:connect'];
  const sign = w.features['solana:signMessage'];
  const send = w.features['solana:signAndSendTransaction'];
  if (!connect || !sign) return null;
  let account: StdAccount | null = null;
  const out: Wallet = {
    name: w.name,
    icon: w.icon ?? null,
    async connect() {
      const out = await connect.connect();
      account = (out?.accounts ?? w.accounts)[0] ?? null;
      if (!account) throw new Error('Your wallet did not share an address. Unlock it and try again.');
      return account.address;
    },
    async signMessage(message: string) {
      if (!account) throw new Error('Choose a wallet first.');
      const [res] = await sign.signMessage({ account, message: new TextEncoder().encode(message) });
      return res.signature as Uint8Array;
    }
  };
  if (send) {
    out.signAndSend = async (tx: Uint8Array, chain: string) => {
      if (!account) throw new Error('Choose a wallet first.');
      const [res] = await send.signAndSendTransaction({ account, transaction: tx, chain });
      return base58(res.signature as Uint8Array);
    };
  }
  return out;
}

type Injected = {
  connect(): Promise<{ publicKey?: { toString(): string } } | void>;
  publicKey?: { toString(): string } | null;
  signMessage(msg: Uint8Array, enc?: string): Promise<{ signature: Uint8Array } | Uint8Array>;
  /** Phantom's request form: the serialised transaction as base58. */
  request?(a: { method: string; params: unknown }): Promise<{ signature?: string; publicKey?: string }>;
};

function fromInjected(name: string, p: Injected | undefined): Wallet | null {
  if (!p || typeof p.connect !== 'function' || typeof p.signMessage !== 'function') return null;
  const out: Wallet = {
    name,
    icon: null,
    async connect() {
      const out = await p.connect();
      const key = (out && 'publicKey' in out && out.publicKey) || p.publicKey;
      if (!key) throw new Error('Your wallet did not share an address. Unlock it and try again.');
      return key.toString();
    },
    async signMessage(message: string) {
      const out = await p.signMessage(new TextEncoder().encode(message), 'utf8');
      return out instanceof Uint8Array ? out : out.signature;
    }
  };
  if (name === 'Phantom' && typeof p.request === 'function') {
    out.signAndSend = async (tx: Uint8Array) => {
      const r = await p.request!({ method: 'signAndSendTransaction', params: { message: base58(tx) } });
      if (!r?.signature) throw new Error('Your wallet did not return the sale\'s signature.');
      return r.signature;
    };
  }
  return out;
}

/** Every wallet in this browser that can sign a message. Wallets announce themselves a moment after load, so this
 *  waits briefly before answering. */
export async function findWallets(waitMs = 250): Promise<Wallet[]> {
  listen();
  await new Promise((r) => setTimeout(r, waitMs));
  const out = new Map<string, Wallet>();
  for (const w of registered) {
    if (w.chains && !w.chains.some((c) => c.startsWith('solana:'))) continue;
    const x = fromStandard(w);
    if (x && !out.has(x.name)) out.set(x.name, x);
  }
  const g = window as unknown as Record<string, any>;
  const injected: [string, Injected | undefined][] = [
    ['Phantom', g.phantom?.solana?.isPhantom ? g.phantom.solana : undefined],
    ['Solflare', g.solflare?.isSolflare ? g.solflare : undefined],
    ['Backpack', g.backpack?.isBackpack ? g.backpack : undefined]
  ];
  for (const [name, p] of injected) {
    if (out.has(name)) continue;
    const x = fromInjected(name, p);
    if (x) out.set(name, x);
  }
  return [...out.values()];
}

const B58 = '123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz';
/** Bytes as base58, the way Solana writes signatures and addresses. */
export function base58(b: Uint8Array): string {
  const digits: number[] = [];
  for (const byte of b) {
    let carry = byte;
    for (let i = 0; i < digits.length; i++) {
      carry += digits[i] << 8;
      digits[i] = carry % 58;
      carry = (carry / 58) | 0;
    }
    while (carry) {
      digits.push(carry % 58);
      carry = (carry / 58) | 0;
    }
  }
  let out = '';
  for (const byte of b) {
    if (byte !== 0) break;
    out += '1';
  }
  for (let i = digits.length - 1; i >= 0; i--) out += B58[digits[i]];
  return out;
}

/** The signature as base64, which the core's /auth/verify reads. */
export const base64 = (b: Uint8Array) => btoa(String.fromCharCode(...b));

/** Whether a wallet error means the person said no (rather than something broke). */
export function refused(e: unknown): boolean {
  const err = e as { code?: number; name?: string; message?: string };
  return err?.code === 4001 || /reject|denied|declin|cancel/i.test(`${err?.name ?? ''} ${err?.message ?? ''}`);
}
