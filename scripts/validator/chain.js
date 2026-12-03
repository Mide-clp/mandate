// The human side of the validator test (core/internal/filing/validator_test.go):
// sets up a Squads v4 multisig on the LOCAL test validator and later approves
// and executes a proposal as the human member. Uses the Squads SDK from
// proposer/node_modules, so the multisig is made and voted on by code that
// is independent of the core's own Squads encoders.
//
//   node scripts/validator/chain.js setup <agent-pubkey>
//   node scripts/validator/chain.js approve <multisig> <index>
//   node scripts/validator/chain.js execute <multisig> <index>
//   node scripts/validator/chain.js alt <address>...   (a lookup table holding them)
//
// MANDATE_VALIDATOR_URL is the validator (loopback only; refused if its
// genesis is mainnet's, devnet's or testnet's). The human member's key is
// generated in memory by the Go test and arrives only in this process's
// environment (MANDATE_VT_HUMAN_SECRET, base64 of 64 bytes). Prints one JSON
// object of public data on stdout.
const { createRequire } = require("node:module");
const path = require("node:path");

const repo = path.resolve(__dirname, "../..");
const req = createRequire(path.join(repo, "proposer", "package.json"));
const web3 = req("@solana/web3.js");
const spl = req("@solana/spl-token");
const multisig = req("@sqds/multisig");

const { Connection, Keypair, LAMPORTS_PER_SOL, PublicKey } = web3;
const PUBLIC_GENESIS = {
  "5eykt4UsFv8P8NJdTREpY1vzqKqZKvdpKuc147dw2N9d": "mainnet",
  EtWTRABZaYq6iMfeYKouRu166VU2xqa1wcaWoxPkrZBG: "devnet",
  "4uhcVJyU9pJkvQyS88uRDiswHXSCkY3zQawwpjk2NsNY": "testnet",
};
const DECIMALS = 6; // USDC-shaped, made up
const MINTED = 100_000n * 10n ** BigInt(DECIMALS);

async function confirmed(c, sig) {
  for (let i = 0; i < 90; i++) {
    const { value } = await c.getSignatureStatuses([sig]);
    const s = value[0];
    if (s && (s.confirmationStatus === "confirmed" || s.confirmationStatus === "finalized")) {
      if (s.err) throw new Error(`landed with error ${JSON.stringify(s.err)}: ${sig}`);
      return sig;
    }
    await new Promise((r) => setTimeout(r, 1000));
  }
  throw new Error(`not confirmed: ${sig}`);
}

async function local() {
  const rpc = process.env.MANDATE_VALIDATOR_URL ?? "";
  const u = new URL(rpc);
  if (u.hostname !== "127.0.0.1" && u.hostname !== "localhost") throw new Error("refusing: not a loopback RPC");
  const c = new Connection(rpc, "confirmed");
  const genesis = await c.getGenesisHash();
  if (PUBLIC_GENESIS[genesis]) throw new Error(`refusing: this RPC is ${PUBLIC_GENESIS[genesis]}`);
  return c;
}

function human() {
  const b = Buffer.from(process.env.MANDATE_VT_HUMAN_SECRET ?? "", "base64");
  if (b.length !== 64) throw new Error("MANDATE_VT_HUMAN_SECRET is not a 64 byte key");
  return Keypair.fromSecretKey(new Uint8Array(b));
}

async function setup(c, agentArg) {
  const agent = new PublicKey(agentArg);
  const h = human();
  const funder = Keypair.generate();
  await confirmed(c, await c.requestAirdrop(funder.publicKey, 100 * LAMPORTS_PER_SOL));
  await confirmed(c, await c.requestAirdrop(h.publicKey, 5 * LAMPORTS_PER_SOL));
  await confirmed(c, await c.requestAirdrop(agent, 2 * LAMPORTS_PER_SOL));

  // Two members: the human with every permission, the agent with Initiate
  // (Propose) only. The human is the only voter, so the threshold is 1.
  const createKey = Keypair.generate();
  const [msPda] = multisig.getMultisigPda({ createKey: createKey.publicKey });
  const [cfgPda] = multisig.getProgramConfigPda({});
  const cfg = await multisig.accounts.ProgramConfig.fromAccountAddress(c, cfgPda);
  const P = multisig.types.Permissions;
  const members = [
    { key: h.publicKey, permissions: P.all() },
    { key: agent, permissions: P.fromPermissions([multisig.types.Permission.Initiate]) },
  ];
  await confirmed(c, await multisig.rpc.multisigCreateV2({ connection: c, treasury: cfg.treasury, createKey, creator: funder,
    multisigPda: msPda, configAuthority: null, threshold: 1, members, timeLock: 0, rentCollector: null }));
  const [vault] = multisig.getVaultPda({ multisigPda: msPda, index: 0 });
  // SOL in the vault pays the trading account's token account rent.
  await confirmed(c, await c.requestAirdrop(vault, 1 * LAMPORTS_PER_SOL));

  const mint = await spl.createMint(c, funder, funder.publicKey, null, DECIMALS);
  const vaultAta = await spl.getOrCreateAssociatedTokenAccount(c, funder, mint, vault, true);
  await spl.mintTo(c, funder, mint, vaultAta.address, funder, MINTED);
  const acct = await multisig.accounts.Multisig.fromAccountAddress(c, msPda);
  return {
    multisig: msPda.toBase58(), vault: vault.toBase58(), mint: mint.toBase58(), decimals: DECIMALS,
    minted: Number(MINTED), human: h.publicKey.toBase58(), threshold: acct.threshold,
    transaction_index: Number(acct.transactionIndex.toString()), permissions: acct.members.map((m) => m.permissions.mask),
  };
}

async function approve(c, ms, index) {
  const h = human();
  const sig = await multisig.rpc.proposalApprove({ connection: c, feePayer: h, member: h, multisigPda: new PublicKey(ms),
    transactionIndex: BigInt(index) });
  return { signature: await confirmed(c, sig) };
}

async function execute(c, ms, index) {
  const h = human();
  const sig = await multisig.rpc.vaultTransactionExecute({ connection: c, feePayer: h, multisigPda: new PublicKey(ms),
    transactionIndex: BigInt(index), member: h.publicKey });
  return { signature: await confirmed(c, sig) };
}

// An address lookup table holding addrs, made and paid by the human, and
// usable once this returns (a table extended in slot n is usable from n+1).
async function alt(c, addrs) {
  const h = human();
  const { AddressLookupTableProgram, Transaction, sendAndConfirmTransaction } = web3;
  const recentSlot = await c.getSlot("finalized");
  const [create, table] = AddressLookupTableProgram.createLookupTable({ authority: h.publicKey, payer: h.publicKey, recentSlot });
  const extend = AddressLookupTableProgram.extendLookupTable({ authority: h.publicKey, payer: h.publicKey, lookupTable: table,
    addresses: addrs.map((a) => new PublicKey(a)) });
  const sig = await sendAndConfirmTransaction(c, new Transaction().add(create, extend), [h], { commitment: "confirmed" });
  const landed = await c.getSlot("confirmed");
  for (let i = 0; i < 60 && (await c.getSlot("confirmed")) <= landed + 1; i++) await new Promise((r) => setTimeout(r, 500));
  const got = await c.getAddressLookupTable(table);
  if (!got.value || got.value.state.addresses.length !== addrs.length) throw new Error("the lookup table does not hold the addresses");
  return { table: table.toBase58(), signature: sig };
}

async function main() {
  const [phase, ...args] = process.argv.slice(2);
  const c = await local();
  let out;
  if (phase === "setup") out = await setup(c, args[0]);
  else if (phase === "approve") out = await approve(c, args[0], args[1]);
  else if (phase === "execute") out = await execute(c, args[0], args[1]);
  else if (phase === "alt") out = await alt(c, args);
  else throw new Error(`unknown phase ${phase}`);
  process.stdout.write(JSON.stringify(out) + "\n");
}

main().catch((e) => {
  console.error("chain.js failed:", e?.message ?? e);
  process.exit(1);
});
