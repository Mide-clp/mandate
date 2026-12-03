// Records real Jupiter answers for the Go tests of the swap route ladder
// (core/internal/jupiter/testdata). Reads only: lite-api quote and
// swap-instructions, then a mainnet RPC getMultipleAccounts to scan the
// answers for wallet addresses. Nothing is signed or sent.
//
// The swap is built for a SYNTHETIC vault: vault 0 of the fixture multisig
// (fixtures/synthetic/chain.json), which nobody owns. The demo multisig is
// never used here.
//
//   (cd proposer && npm ci --ignore-scripts)
//   MANDATE_KEYS_DIR=/path/to/keys node --experimental-strip-types scripts/spikes/jupiter-record.ts [--anonymise]
//
// --anonymise only rescans and anonymises the files already recorded.
//
// The scan: every address-shaped string in the answers is read from the
// chain; one that is a System-owned account with no data on the ed25519
// curve (a wallet; PDAs are off the curve) and is not the synthetic vault
// fails the run, and so does any value from the keys
// folder. Only counts and short forms are printed.
const { createRequire } = require("node:module");
const path = require("node:path");
const fs = require("node:fs");
const { createHash } = require("node:crypto");

const repo = path.resolve(__dirname, "../..");
const req = createRequire(path.join(repo, "proposer", "package.json"));
const web3 = req("@solana/web3.js");
const multisig = req("@sqds/multisig");
const { Connection, PublicKey } = web3;

const KEYS = process.env.MANDATE_KEYS_DIR ?? path.join(repo, "data", "keys");
const OUT = path.join(repo, "core", "internal", "jupiter", "testdata");
const JUP = "https://lite-api.jup.ag/swap/v1";
const USDC = "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v";
const JUPT = "JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN";
const WSOL = "So11111111111111111111111111111111111111112";
const SYSTEM = "11111111111111111111111111111111";
const TOKEN = "TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA";
const TOKEN22 = "TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb";
const short = (s: string) => `${s.slice(0, 4)}…${s.slice(-4)}`;

// Each case: a file stem and the quote query. The ladder test replays them.
const CASES: [string, string, string, string, string][] = [
  // stem, input, amount (raw), maxAccounts, extra
  ["jup_usdc_ma40", JUPT, "50000000000", "40", ""],
  ["jup_usdc_ma30", JUPT, "50000000000", "30", ""],
  ["jup_usdc_direct", JUPT, "50000000000", "40", "&onlyDirectRoutes=true"],
  ["jup_usdc_ma64", JUPT, "50000000000", "64", ""],
  ["sol_usdc_ma40", WSOL, "2000000000", "40", ""],
];

async function main() {
  const synth = JSON.parse(fs.readFileSync(path.join(repo, "fixtures", "synthetic", "chain.json"), "utf8"));
  const [vault] = multisig.getVaultPda({ multisigPda: new PublicKey(synth.multisig), index: 0 });
  console.log(`synthetic vault ${short(vault.toBase58())} (fixture multisig, vault 0)`);
  fs.mkdirSync(OUT, { recursive: true });
  const written: string[] = [];
  for (const [stem, input, amount, ma, extra] of CASES) {
    const q = await (await fetch(`${JUP}/quote?inputMint=${input}&outputMint=${USDC}&amount=${amount}&slippageBps=50&maxAccounts=${ma}${extra}`)).json();
    if (q.error) throw new Error(`${stem}: quote ${q.error}`);
    const si = await (await fetch(`${JUP}/swap-instructions`, {
      method: "POST", headers: { "content-type": "application/json" },
      body: JSON.stringify({ quoteResponse: q, userPublicKey: vault.toBase58(), wrapAndUnwrapSol: true, useSharedAccounts: true }),
    })).json();
    if (si.error) throw new Error(`${stem}: swap-instructions ${si.error}`);
    // Drop what the Go side does not read and that only adds addresses.
    delete q.mostReliableAmmsQuoteReport;
    fs.writeFileSync(path.join(OUT, `${stem}.quote.json`), JSON.stringify(q, null, 1) + "\n");
    fs.writeFileSync(path.join(OUT, `${stem}.swap.json`), JSON.stringify(si, null, 1) + "\n");
    written.push(stem);
    console.log(`${stem}: ${q.routePlan.length} hop(s), ${(si.addressLookupTableAddresses ?? []).length} lookup table(s), out ≥ ${q.otherAmountThreshold}`);
  }
  const noRoute = await (await fetch(`${JUP}/quote?inputMint=${USDC}&outputMint=${USDC}&amount=1000000&slippageBps=50`)).json();
  fs.writeFileSync(path.join(OUT, "no_route.quote.json"), JSON.stringify(noRoute, null, 1) + "\n");
  console.log(`no_route: ${noRoute.error ? "error answer recorded" : "unexpected: a route was returned"}`);
  await scanAndAnonymise(written, vault);
}

// scanAndAnonymise checks the answers for keys-folder values and wallets,
// then replaces every account that is not a program, a mint or one of the
// synthetic vault's own (derived, not on chain) accounts with a synthetic
// stand-in: base58 of sha256("mandate-jupiter-fixture:" + address). The same
// address gets the same stand-in in every file, so the routes keep their
// shape; no third party's pool, vault, oracle or lookup table address is
// committed. Runs of characters inside base64 data are left alone.
async function scanAndAnonymise(stems: string[], vault: any) {
  const files = stems.flatMap((s) => [`${s}.quote.json`, `${s}.swap.json`]);
  const text = files.map((f) => fs.readFileSync(path.join(OUT, f), "utf8")).join("\n");
  for (const f of fs.readdirSync(KEYS)) {
    const v = fs.readFileSync(path.join(KEYS, f), "utf8").replace(/\s/g, "");
    if (v.length >= 12 && text.includes(v)) throw new Error(`scan: the value of ${f} is in the recorded answers`);
  }
  const RUN = /[1-9A-HJ-NP-Za-km-z]{32,88}/g;
  const isKey = (a: string) => { try { new PublicKey(a); return a.length <= 44; } catch { return false; } };
  const addrs = [...new Set(text.match(RUN) ?? [])].filter(isKey);
  const conn = new Connection(fs.readFileSync(path.join(KEYS, "solana_rpc_url"), "utf8").trim(), "confirmed");
  const wallets: string[] = [];
  const replace = new Map<string, string>();
  let missing = 0, pdas = 0, programs = 0, mints = 0;
  for (let i = 0; i < addrs.length; i += 100) {
    const batch = addrs.slice(i, i + 100);
    const infos = await conn.getMultipleAccountsInfo(batch.map((a) => new PublicKey(a)));
    infos.forEach((info: any, j: number) => {
      const a = batch[j];
      if (!info) { missing++; return; } // the synthetic vault and its derived accounts
      if (info.executable) { programs++; return; }
      const owner = info.owner.toBase58();
      const token = owner === TOKEN || owner === TOKEN22;
      if (token && (info.data.length === 82 || (owner === TOKEN22 && info.data.length > 165 && info.data[165] === 1))) { mints++; return; }
      if (owner === SYSTEM && info.data.length === 0 && a !== vault.toBase58()) {
        // A System-owned empty account off the curve is a program's PDA
        // (an AMM or Jupiter authority), which no person can hold.
        if (PublicKey.isOnCurve(new PublicKey(a).toBytes())) wallets.push(a);
        else pdas++;
      }
      replace.set(a, new PublicKey(createHash("sha256").update("mandate-jupiter-fixture:" + a).digest()).toBase58());
    });
  }
  console.log(`scan: ${addrs.length} keys; ${programs} programs and ${mints} mints kept; ${missing} not on chain (the synthetic vault's accounts) kept; ${pdas} program authorities; ${wallets.length} wallet(s)`);
  if (wallets.length) {
    console.log(`wallets: ${wallets.map(short).join(", ")}`);
    process.exit(2);
  }
  for (const f of files) {
    const p = path.join(OUT, f);
    fs.writeFileSync(p, fs.readFileSync(p, "utf8").replace(RUN, (m: string) => replace.get(m) ?? m));
  }
  console.log(`anonymised: ${replace.size} pool, vault, oracle, authority and lookup table accounts replaced by synthetic stand-ins`);
}

const STEMS = CASES.map((c) => c[0]);
const run = process.argv.includes("--anonymise")
  ? () => scanAndAnonymise(STEMS, multisig.getVaultPda({ multisigPda: new PublicKey(JSON.parse(fs.readFileSync(path.join(repo, "fixtures", "synthetic", "chain.json"), "utf8")).multisig), index: 0 })[0])
  : main;
run().catch((e: any) => { console.error(String(e?.message ?? e).replace(/https?:\/\/\S+/g, "<rpc>")); process.exit(1); });
