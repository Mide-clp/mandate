// Spike S3: does a Jupiter swap fit inside a Squads v4 vault transaction?
// Reads only: it builds the agent's vaultTransactionCreate + proposalCreate
// around a Jupiter swap (quote + swap-instructions, with its address lookup
// tables) for a real multisig, then asks a mainnet RPC to simulate it with
// sigVerify false and replaceRecentBlockhash true. Nothing is signed and
// nothing is sent. It also simulates the swap itself as the vault would run
// it at execution, to see that the route executes from the vault's balances.
//
//   (cd proposer && npm ci --ignore-scripts)
//   MANDATE_KEYS_DIR=/path/to/keys node --experimental-strip-types scripts/spikes/swap-fit.ts [inputMint] [fraction] [rawAmount]
//
// Keys folder: mandate_multisig (the multisig account address), solana_rpc_url,
// mandate_agent.json (only its public key is used). No address is printed in full.
const { createRequire } = require("node:module");
const path = require("node:path");
const fs = require("node:fs");

const repo = path.resolve(__dirname, "../..");
const req = createRequire(path.join(repo, "proposer", "package.json"));
const web3 = req("@solana/web3.js");
const multisig = req("@sqds/multisig");
const { Connection, Keypair, PublicKey, TransactionMessage, VersionedTransaction, TransactionInstruction } = web3;

const KEYS = process.env.MANDATE_KEYS_DIR ?? path.join(repo, "data", "keys");
const read = (n: string) => fs.readFileSync(path.join(KEYS, n), "utf8").trim();
const short = (k: any) => { const s = k.toBase58(); return `${s.slice(0, 4)}…${s.slice(-4)}`; };
const USDC = "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v";
const WSOL = "So11111111111111111111111111111111111111112";
const JUP = process.env.JUP_API ?? "https://lite-api.jup.ag/swap/v1";
const LIMIT = 1232; // bytes, one Solana transaction packet

function ix(j: any) {
  return new TransactionInstruction({
    programId: new PublicKey(j.programId),
    keys: j.accounts.map((a: any) => ({ pubkey: new PublicKey(a.pubkey), isSigner: a.isSigner, isWritable: a.isWritable })),
    data: Buffer.from(j.data, "base64"),
  });
}

async function main() {
  const retry = async (u: any, o: any) => { for (let i = 0; ; i++) { try { return await fetch(u, o); } catch (e) { if (i >= 4) throw e; await new Promise((r) => setTimeout(r, 500 * (i + 1))); } } };
  const conn = new Connection(read("solana_rpc_url"), { commitment: "confirmed", fetch: retry });
  const msPda = new PublicKey(read("mandate_multisig"));
  const agent = Keypair.fromSecretKey(Uint8Array.from(JSON.parse(read("mandate_agent.json")))).publicKey;
  const [vault] = multisig.getVaultPda({ multisigPda: msPda, index: 0 });
  const ms = await multisig.accounts.Multisig.fromAccountAddress(conn, msPda);
  const next = BigInt(ms.transactionIndex.toString()) + 1n;
  console.log(`multisig ${short(msPda)}, vault ${short(vault)}, threshold ${ms.threshold} of ${ms.members.length}, next index ${next}`);
  console.log(`agent ${short(agent)} is a member: ${ms.members.some((m: any) => m.key.equals(agent))}`);

  // What to sell: argv[2], else the vault's largest SPL balance that is not USDC, else SOL.
  const fraction = Number(process.argv[3] ?? "0.5");
  let inputMint = process.argv[2], amount = 0n;
  const toks = await conn.getParsedTokenAccountsByOwner(vault, { programId: new PublicKey("TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA") });
  const t22 = await conn.getParsedTokenAccountsByOwner(vault, { programId: new PublicKey("TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb") });
  const held = [...toks.value, ...t22.value].map((a: any) => a.account.data.parsed.info)
    .filter((i: any) => i.mint !== USDC && BigInt(i.tokenAmount.amount) > 0n);
  const sol = BigInt(await conn.getBalance(vault));
  console.log(`vault holds ${held.length} non-USDC token balance(s) and ${(Number(sol) / 1e9).toFixed(4)} SOL`);
  if (!inputMint) {
    const best = held.sort((a: any, b: any) => (b.tokenAmount.uiAmount ?? 0) - (a.tokenAmount.uiAmount ?? 0))[0];
    inputMint = best ? best.mint : WSOL;
  }
  const h = held.find((i: any) => i.mint === inputMint);
  const bal = h ? BigInt(h.tokenAmount.amount) : inputMint === WSOL ? sol : 0n;
  amount = process.argv[4] ? BigInt(process.argv[4]) : bal > 0n ? BigInt(Math.floor(Number(bal) * fraction)) : 1_000_000n;
  if (process.argv[4]) console.log(`amount given: ${amount} base units (the vault holds ${bal}); execution from this vault is expected to fail for lack of funds`);
  console.log(`selling ${fraction * 100}% of the vault's balance of ${inputMint.slice(0, 4)}… for USDC (balance known: ${bal > 0n})`);

  let quote: any;
  for (const direct of [false, true]) {
    const q = await fetch(`${JUP}/quote?inputMint=${inputMint}&outputMint=${USDC}&amount=${amount}&slippageBps=100&maxAccounts=${process.env.MAX_ACCOUNTS ?? "40"}${direct ? "&onlyDirectRoutes=true" : ""}`);
    quote = await q.json();
    if (!quote.error) break;
  }
  if (quote.error) throw new Error(`Jupiter quote: ${quote.error}`);
  console.log(`route: ${quote.routePlan.map((r: any) => r.swapInfo.label).join(" → ")}; out ≥ ${quote.otherAmountThreshold} (USDC base units), price impact ${quote.priceImpactPct}`);

  const si = await (await fetch(`${JUP}/swap-instructions`, {
    method: "POST", headers: { "content-type": "application/json" },
    body: JSON.stringify({ quoteResponse: quote, userPublicKey: vault.toBase58(), wrapAndUnwrapSol: true, useSharedAccounts: true }),
  })).json();
  if (si.error) throw new Error(`Jupiter swap-instructions: ${si.error}`);
  const inner = [...(si.setupInstructions ?? []), si.swapInstruction, ...(si.cleanupInstruction ? [si.cleanupInstruction] : [])].map(ix);
  const alts = (await Promise.all((si.addressLookupTableAddresses ?? []).map((a: string) => conn.getAddressLookupTable(new PublicKey(a)))))
    .map((r: any) => r.value).filter(Boolean);
  console.log(`inner: ${inner.length} instruction(s), ${alts.length} lookup table(s); compute budget instructions left out (they do not apply inside a vault transaction)`);

  const { blockhash } = await conn.getLatestBlockhash();
  const innerMsg = new TransactionMessage({ payerKey: vault, recentBlockhash: blockhash, instructions: inner });

  // Outer: the agent proposes. Fee payer: the agent if funded, else any funded member (simulation needs no signature).
  const agentSol = await conn.getBalance(agent);
  let payer = agent;
  if (agentSol < 5_000_000) {
    for (const m of ms.members) if ((await conn.getBalance(m.key)) >= 5_000_000) { payer = m.key; break; }
  }
  console.log(`fee and rent payer for the simulation: ${payer.equals(agent) ? "the agent" : "another member"} (${short(payer)})`);
  const create = multisig.instructions.vaultTransactionCreate({
    multisigPda: msPda, transactionIndex: next, creator: agent, rentPayer: payer, vaultIndex: 0,
    ephemeralSigners: 0, transactionMessage: innerMsg, addressLookupTableAccounts: alts,
  });
  const propose = multisig.instructions.proposalCreate({ multisigPda: msPda, transactionIndex: next, creator: agent, rentPayer: payer });

  const outer = (ixs: any[]) => new VersionedTransaction(new TransactionMessage({ payerKey: payer, recentBlockhash: blockhash, instructions: ixs }).compileToV0Message());
  const report: any = {};
  for (const [name, ixs] of [["create + propose (one transaction)", [create, propose]], ["create alone", [create]]] as const) {
    const tx = outer(ixs as any[]);
    let size = -1;
    try { size = tx.serialize().length; } catch (e: any) { size = -1; }
    const raw = size > 0 ? size : (tx.message.serialize().length + 1 + 64 * tx.message.header.numRequiredSignatures);
    const sim = await conn.simulateTransaction(tx, { sigVerify: false, replaceRecentBlockhash: true });
    report[name] = { bytes: raw, fits: raw <= LIMIT, err: sim.value.err, units: sim.value.unitsConsumed };
    console.log(`${name}: ${raw} bytes (limit ${LIMIT}) → ${raw <= LIMIT ? "fits" : "TOO BIG"}; simulation ${sim.value.err ? "failed " + JSON.stringify(sim.value.err) : "ok"}, ${sim.value.unitsConsumed} units`);
    if (sim.value.err) console.log((sim.value.logs ?? []).slice(-6).join("\n"));
  }

  // Execution: the swap as the vault would run it, simulated from the vault's real balances.
  const exec = new VersionedTransaction(innerMsg.compileToV0Message(alts));
  const xs = await conn.simulateTransaction(exec, { sigVerify: false, replaceRecentBlockhash: true });
  console.log(`swap run as the vault: simulation ${xs.value.err ? "failed " + JSON.stringify(xs.value.err) : "ok"}, ${xs.value.unitsConsumed} units`);
  if (xs.value.err) console.log((xs.value.logs ?? []).slice(-6).join("\n"));
  // vaultTransactionExecute passes the inner accounts as remaining accounts and can use the same lookup tables.
  console.log(`inner message: ${innerMsg.compileToV0Message(alts).serialize().length} bytes compiled with its lookup tables`);
}

main().catch((e) => { console.error(String(e?.message ?? e).replace(/https?:\/\/\S+/g, "<rpc>")); process.exit(1); });
