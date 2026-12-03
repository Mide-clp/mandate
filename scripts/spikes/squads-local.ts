// Spike S2, spike S5 and the full proposal path, on the LOCAL test
// validator only (scripts/spikes/validator/compose.yaml), with the Squads v4
// program and its config cloned from mainnet. Every key is generated in
// memory here and dies with the process; nothing is written to the repo.
//
//   docker compose -f scripts/spikes/validator/compose.yaml up -d
//   (cd proposer && npm ci --ignore-scripts && npm run build)
//   node --experimental-strip-types scripts/spikes/squads-local.ts
//
// It refuses to run unless the RPC is on loopback and its genesis hash is
// not mainnet's, devnet's or testnet's.
const { createRequire } = require("node:module");
const path = require("node:path");
const fs = require("node:fs");
const os = require("node:os");
const { execFileSync } = require("node:child_process");

const repo = path.resolve(__dirname, "../..");
const req = createRequire(path.join(repo, "proposer", "package.json"));
const web3 = req("@solana/web3.js");
const spl = req("@solana/spl-token");
const multisig = req("@sqds/multisig");
const proposer = req("./dist/src/server.js");

const { Connection, Keypair, LAMPORTS_PER_SOL, PublicKey, SystemProgram, TransactionMessage } = web3;
const RPC = process.env.MANDATE_SPIKE_RPC_URL ?? "http://127.0.0.1:18899";
const PUBLIC_GENESIS: Record<string, string> = {
  "5eykt4UsFv8P8NJdTREpY1vzqKqZKvdpKuc147dw2N9d": "mainnet",
  EtWTRABZaYq6iMfeYKouRu166VU2xqa1wcaWoxPkrZBG: "devnet",
  "4uhcVJyU9pJkvQyS88uRDiswHXSCkY3zQawwpjk2NsNY": "testnet",
};
const evidence: Record<string, unknown> = {};

function log(k: string, v: unknown) {
  evidence[k] = v;
  console.log(`${k}: ${typeof v === "string" ? v : JSON.stringify(v)}`);
}

async function confirmed(c: any, sig: string): Promise<{ sig: string; err: unknown }> {
  for (let i = 0; i < 60; i++) {
    const { value } = await c.getSignatureStatuses([sig]);
    const s = value[0];
    if (s && (s.confirmationStatus === "confirmed" || s.confirmationStatus === "finalized")) return { sig, err: s.err };
    await new Promise((r) => setTimeout(r, 1000));
  }
  throw new Error(`not confirmed: ${sig}`);
}

// Sends with preflight off, so a refusal lands on chain as a failed
// transaction with the program's error code (evidence), rather than only a
// failed simulation.
async function attempt(c: any, name: string, fn: () => Promise<string>) {
  try {
    const sig = await fn();
    const r = await confirmed(c, sig);
    let decoded: string | null = null;
    const custom = (r.err as any)?.InstructionError?.[1]?.Custom;
    if (typeof custom === "number") decoded = multisig.generated.errorFromCode(custom)?.name ?? null;
    log(name, { signature: r.sig, ok: r.err === null, err: r.err, squads_error: decoded });
    return r.err === null;
  } catch (e: any) {
    log(name, { ok: false, thrown: String(e?.message ?? e).slice(0, 300) });
    return false;
  }
}

function runGo(phase: string, input: object, agentSecret?: Uint8Array): any {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "mandate-spike-"));
  const inPath = path.join(dir, "in.json");
  const outPath = path.join(dir, "out.json");
  fs.writeFileSync(inPath, JSON.stringify(input), { mode: 0o600 }); // public data only
  try {
    const env: Record<string, string> = { ...process.env, MANDATE_SPIKE_PHASE: phase, MANDATE_SPIKE_IN: inPath, MANDATE_SPIKE_OUT: outPath, MANDATE_SPIKE_RPC_URL: RPC };
    if (agentSecret) env.MANDATE_SPIKE_AGENT_SECRET = Buffer.from(agentSecret).toString("base64"); // child env only, never a file
    execFileSync("go", ["test", "-tags", "spike", "-run", "^TestSpike$", "-count=1", "./internal/proposal/"], { cwd: path.join(repo, "core"), env, stdio: ["ignore", "ignore", "inherit"] });
    return JSON.parse(fs.readFileSync(outPath, "utf8"));
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

async function main() {
  const u = new URL(RPC);
  if (u.hostname !== "127.0.0.1" && u.hostname !== "localhost") throw new Error("refusing: not a loopback RPC");
  const c = new Connection(RPC, "confirmed");
  const genesis = await c.getGenesisHash();
  if (PUBLIC_GENESIS[genesis]) throw new Error(`refusing: this RPC is ${PUBLIC_GENESIS[genesis]}`);
  log("validator", { rpc: RPC, genesis, version: (await c.getVersion())["solana-core"] });

  const funder = Keypair.generate();
  const [a, b, cc, agent] = [Keypair.generate(), Keypair.generate(), Keypair.generate(), Keypair.generate()];
  await confirmed(c, await c.requestAirdrop(funder.publicKey, 100 * LAMPORTS_PER_SOL));
  for (const k of [a, b, cc, agent]) await confirmed(c, await c.requestAirdrop(k.publicKey, 2 * LAMPORTS_PER_SOL));

  // A 2-of-3 multisig plus a fourth member, the agent, with Initiate only.
  const createKey = Keypair.generate();
  const [msPda] = multisig.getMultisigPda({ createKey: createKey.publicKey });
  const [cfgPda] = multisig.getProgramConfigPda({});
  const cfg = await multisig.accounts.ProgramConfig.fromAccountAddress(c, cfgPda);
  const P = multisig.types.Permissions;
  const all = P.all();
  const members = [
    { key: a.publicKey, permissions: all },
    { key: b.publicKey, permissions: all },
    { key: cc.publicKey, permissions: all },
    { key: agent.publicKey, permissions: P.fromPermissions([multisig.types.Permission.Initiate]) },
  ];
  const created = await attempt(c, "multisig_create", () =>
    multisig.rpc.multisigCreateV2({ connection: c, treasury: cfg.treasury, createKey, creator: funder, multisigPda: msPda,
      configAuthority: null, threshold: 2, members, timeLock: 0, rentCollector: null, sendOptions: { skipPreflight: true } }));
  if (!created) throw new Error("multisig not created");
  const [vault] = multisig.getVaultPda({ multisigPda: msPda, index: 0 });
  await confirmed(c, await c.requestAirdrop(vault, 1 * LAMPORTS_PER_SOL));
  const acct = await multisig.accounts.Multisig.fromAccountAddress(c, msPda);
  log("multisig", { threshold: acct.threshold, members: acct.members.map((m: any) => m.permissions.mask) });

  // ---- S2: the Initiate-only member proposes; approve and execute fail.
  const idx1 = BigInt(acct.transactionIndex.toString()) + 1n;
  const s2Dest = Keypair.generate().publicKey;
  const s2msg = new TransactionMessage({ payerKey: vault, recentBlockhash: (await c.getLatestBlockhash()).blockhash,
    instructions: [SystemProgram.transfer({ fromPubkey: vault, toPubkey: s2Dest, lamports: 0.01 * LAMPORTS_PER_SOL })] });
  const so = { skipPreflight: true };
  const vtcOk = await attempt(c, "s2_agent_vault_transaction_create", () =>
    multisig.rpc.vaultTransactionCreate({ connection: c, feePayer: agent, multisigPda: msPda, transactionIndex: idx1, creator: agent.publicKey,
      vaultIndex: 0, ephemeralSigners: 0, transactionMessage: s2msg, sendOptions: so }));
  const pcOk = await attempt(c, "s2_agent_proposal_create", () =>
    multisig.rpc.proposalCreate({ connection: c, feePayer: agent, creator: agent, multisigPda: msPda, transactionIndex: idx1, sendOptions: so }));
  const approveOk = await attempt(c, "s2_agent_proposal_approve", () =>
    multisig.rpc.proposalApprove({ connection: c, feePayer: agent, member: agent, multisigPda: msPda, transactionIndex: idx1, sendOptions: so }));
  await attempt(c, "s2_member_a_approve", () => multisig.rpc.proposalApprove({ connection: c, feePayer: a, member: a, multisigPda: msPda, transactionIndex: idx1, sendOptions: so }));
  await attempt(c, "s2_member_b_approve", () => multisig.rpc.proposalApprove({ connection: c, feePayer: b, member: b, multisigPda: msPda, transactionIndex: idx1, sendOptions: so }));
  const execOk = await attempt(c, "s2_agent_vault_transaction_execute", () =>
    multisig.rpc.vaultTransactionExecute({ connection: c, feePayer: agent, multisigPda: msPda, transactionIndex: idx1, member: agent.publicKey, sendOptions: so }));
  const memberExecOk = await attempt(c, "s2_member_a_execute", () =>
    multisig.rpc.vaultTransactionExecute({ connection: c, feePayer: a, multisigPda: msPda, transactionIndex: idx1, member: a.publicKey, sendOptions: so }));
  log("S2", vtcOk && pcOk && !approveOk && !execOk && memberExecOk ? "YES" : "NO");

  // ---- Full path: the Go builder files a token transfer from a funded vault.
  const decimals = 9;
  const mint = await spl.createMint(c, funder, funder.publicKey, null, decimals);
  const vaultAta = await spl.getOrCreateAssociatedTokenAccount(c, funder, mint, vault, true);
  await spl.mintTo(c, funder, mint, vaultAta.address, funder, 100_000n * 10n ** 9n);
  const trading = Keypair.generate().publicKey; // the "trading account" owner
  const amount = 41_000n * 10n ** 9n;
  const idx2 = BigInt((await multisig.accounts.Multisig.fromAccountAddress(c, msPda)).transactionIndex.toString()) + 1n;
  const input: any = { multisig: msPda.toBase58(), vault_index: 0, agent: agent.publicKey.toBase58(), mint: mint.toBase58(),
    token_program: spl.TOKEN_PROGRAM_ID.toBase58(), decimals, amount: Number(amount), destination: trading.toBase58(),
    transaction_index: Number(idx2) };

  // S5: Go builds the inner message; the proposer (SDK) wraps it; Go
  // decodes the SDK filing and compares it with the inner message field by
  // field (inside the "file" phase), then files its own build.
  const inner = runGo("inner", input);
  log("inner_check", inner.inner_check);
  const sdk = await proposer.build({ connection: c }, { multisig: input.multisig, vault_index: 0, creator: input.agent, message_base64: inner.inner_base64 });
  log("proposer_build", { transaction_index: sdk.transaction_index, squads_proposal: sdk.squads_proposal });
  const filed = runGo("file", { ...input, sdk_outer_base64: sdk.transaction_base64 }, agent.secretKey);
  log("go_file", filed);
  const s5 = filed.s5_sdk_outer_check?.ok === true && filed.stored_message_equal === true;
  log("S5", s5 ? "YES" : "NO");

  await attempt(c, "path_member_a_approve", () => multisig.rpc.proposalApprove({ connection: c, feePayer: a, member: a, multisigPda: msPda, transactionIndex: idx2, sendOptions: so }));
  await attempt(c, "path_member_b_approve", () => multisig.rpc.proposalApprove({ connection: c, feePayer: b, member: b, multisigPda: msPda, transactionIndex: idx2, sendOptions: so }));
  await attempt(c, "path_member_c_execute", () =>
    multisig.rpc.vaultTransactionExecute({ connection: c, feePayer: cc, multisigPda: msPda, transactionIndex: idx2, member: cc.publicKey, sendOptions: so }));
  const status = runGo("status", input);
  log("go_status", status);
  log("proposer_status", await proposer.status({ connection: c }, new URLSearchParams({ multisig: input.multisig, index: String(idx2) })));
  const pathOk = filed.filing_confirmation && status.proposal_status === "executed" && status.destination_amount === input.amount;
  log("PROPOSAL_PATH", pathOk ? "YES" : "NO");
}

main().catch((e) => {
  console.error("spike failed:", e?.message ?? e);
  process.exit(1);
});
