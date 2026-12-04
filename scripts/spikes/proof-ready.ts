// Proof-run readiness: reads only. Prints what the operator must fund before
// the mainnet proof: the multisig, its vault (index 0) and the agent's key,
// with their SOL balances, the vault's token balances, the threshold, time lock
// and the agent's permissions. Nothing is signed or sent.
//
//   (cd proposer && npm ci --ignore-scripts)
//   MANDATE_KEYS_DIR=/path/to/keys node --experimental-strip-types scripts/spikes/proof-ready.ts [--full]
//
// Addresses print in short form unless --full is given (for the operator's
// funding message only; never paste the full form into a commit or note).
const { createRequire } = require("node:module");
const path = require("node:path");
const fs = require("node:fs");

const repo = path.resolve(__dirname, "../..");
const req = createRequire(path.join(repo, "proposer", "package.json"));
const { Connection, Keypair, PublicKey } = req("@solana/web3.js");
const multisig = req("@sqds/multisig");

const KEYS = process.env.MANDATE_KEYS_DIR ?? path.join(repo, "data", "keys");
const read = (n: string) => fs.readFileSync(path.join(KEYS, n), "utf8").trim();
const full = process.argv.includes("--full");
const show = (k: any) => { const s = k.toBase58(); return full ? s : `${s.slice(0, 4)}…${s.slice(-4)}`; };
const TOKEN = new PublicKey("TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA");
const TOKEN22 = new PublicKey("TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb");

async function main() {
  const conn = new Connection(read("solana_rpc_url"), "confirmed");
  const msPda = new PublicKey(read("mandate_multisig"));
  const agent = Keypair.fromSecretKey(Uint8Array.from(JSON.parse(read("mandate_agent.json")))).publicKey;
  const ms = await multisig.accounts.Multisig.fromAccountAddress(conn, msPda);
  const [vault] = multisig.getVaultPda({ multisigPda: msPda, index: 0 });
  const me = ms.members.find((m: any) => m.key.equals(agent));
  const mask = me ? me.permissions.mask : 0;
  const perms = ["Propose", "Vote", "Execute"].filter((_, i) => mask & (1 << i));
  const sol = async (k: any) => (await conn.getBalance(k)) / 1e9;
  console.log(`multisig  ${show(msPda)}  ${ms.threshold} of ${ms.members.length} members, time lock ${ms.timeLock} seconds, next transaction ${Number(ms.transactionIndex) + 1}`);
  console.log(`vault     ${show(vault)}  ${(await sol(vault)).toFixed(6)} SOL`);
  console.log(`agent     ${show(agent)}  ${(await sol(agent)).toFixed(6)} SOL, member: ${!!me}, may: ${perms.join(", ") || "nothing"}`);
  for (const pid of [TOKEN, TOKEN22]) {
    const r = await conn.getParsedTokenAccountsByOwner(vault, { programId: pid });
    for (const a of r.value) {
      const i = a.account.data.parsed.info;
      console.log(`  token ${show(new PublicKey(i.mint))}  ${i.tokenAmount.uiAmountString}`);
    }
  }
  for (const m of ms.members) {
    const p = ["Propose", "Vote", "Execute"].filter((_, i) => m.permissions.mask & (1 << i));
    console.log(`  member ${show(m.key)}${m.key.equals(agent) ? " (agent)" : ""}: ${p.join(", ")}`);
  }
}
main().catch((e) => { console.error(String(e).replace(/https?:\/\/\S+/g, "<rpc>")); process.exit(1); });
