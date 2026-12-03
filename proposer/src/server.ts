// The proposer: builds the unsigned Squads v4 filing for a vault message
// and reads a proposal's status. It holds no key and signs nothing; the
// core inspects whatever it returns (guard.CheckOuter) before the agent key
// signs. Two routes plus a health check, on the compose network only.
import { readFileSync } from "node:fs";
import http from "node:http";
import { Connection, PublicKey, TransactionMessage, VersionedTransaction } from "@solana/web3.js";
import * as multisig from "@sqds/multisig";
import { BadRequest, PROGRAM_ID, parseIndex, parseKey, parseMessage, parseVaultIndex, statusWord, wireMessageToSquadsBytes } from "./squads";

const MAX_BODY = 16 * 1024;

export interface Chain {
  connection: Connection;
}

type Json = Record<string, unknown>;

export async function build(chain: Chain, body: Json): Promise<Json> {
  const multisigPda = parseKey(body.multisig, "multisig");
  const vaultIndex = parseVaultIndex(body.vault_index);
  const creator = parseKey(body.creator, "creator");
  const wire = parseMessage(body.message_base64);

  const [vaultPda] = multisig.getVaultPda({ multisigPda, index: vaultIndex });
  let converted;
  try {
    converted = wireMessageToSquadsBytes(wire);
  } catch (e) {
    if (e instanceof BadRequest) throw e;
    throw new BadRequest("bad_message", "The message could not be read as a Solana message.");
  }
  if (!converted.payer.equals(vaultPda)) {
    throw new BadRequest("payer_not_vault", "The message is not paid for by the vault.");
  }

  const account = await multisig.accounts.Multisig.fromAccountAddress(chain.connection, multisigPda);
  const transactionIndex = BigInt(account.transactionIndex.toString()) + 1n;
  const [transactionPda] = multisig.getTransactionPda({ multisigPda, index: transactionIndex });
  const [proposalPda] = multisig.getProposalPda({ multisigPda, transactionIndex });

  const vtc = multisig.generated.createVaultTransactionCreateInstruction(
    { multisig: multisigPda, transaction: transactionPda, creator, rentPayer: creator },
    { args: { vaultIndex, ephemeralSigners: 0, transactionMessage: converted.bytes, memo: null } },
    PROGRAM_ID,
  );
  const pc = multisig.instructions.proposalCreate({ multisigPda, transactionIndex, creator, rentPayer: creator, isDraft: false });
  const { blockhash } = await chain.connection.getLatestBlockhash("confirmed");
  const legacy = (instructions: typeof vtc[]) =>
    new VersionedTransaction(new TransactionMessage({ payerKey: creator, recentBlockhash: blockhash, instructions }).compileToLegacyMessage());
  const out: Json = {
    transaction_index: Number(transactionIndex),
    squads_transaction: transactionPda.toBase58(),
    squads_proposal: proposalPda.toBase58(),
  };
  // split: the vault transaction and the proposal in two transactions, for
  // a vault message too large to share a packet with the proposal.
  if (body.split === true) {
    out.transaction_base64 = Buffer.from(legacy([vtc]).serialize()).toString("base64");
    out.propose_transaction_base64 = Buffer.from(legacy([pc]).serialize()).toString("base64");
  } else {
    out.transaction_base64 = Buffer.from(legacy([vtc, pc]).serialize()).toString("base64");
  }
  return out;
}

export async function status(chain: Chain, q: URLSearchParams): Promise<Json> {
  const multisigPda = parseKey(q.get("multisig") ?? undefined, "multisig");
  const index = parseIndex(q.get("index") ?? undefined);
  const [proposalPda] = multisig.getProposalPda({ multisigPda, transactionIndex: index });
  const info = await chain.connection.getAccountInfo(proposalPda, "confirmed");
  if (!info) return { status: "none", approvals: 0, rejections: 0, executed_signature: null };
  if (!info.owner.equals(PROGRAM_ID)) throw new BadRequest("not_squads", "The proposal account is not owned by Squads.");
  const [p] = multisig.accounts.Proposal.fromAccountInfo(info);
  const word = statusWord(p.status.__kind);
  let executed: string | null = null;
  if (word === "executed") executed = await findExecution(chain.connection, multisigPda, index);
  return { status: word, approvals: p.approved.length, rejections: p.rejected.length, executed_signature: executed };
}

/** The newest successful transaction on the proposal that logs the execute instruction. */
async function findExecution(c: Connection, multisigPda: PublicKey, index: bigint): Promise<string | null> {
  const [proposalPda] = multisig.getProposalPda({ multisigPda, transactionIndex: index });
  const sigs = await c.getSignaturesForAddress(proposalPda, { limit: 10 }, "confirmed");
  for (const s of sigs.filter((x) => x.err === null).slice(0, 5)) {
    const tx = await c.getTransaction(s.signature, { maxSupportedTransactionVersion: 0, commitment: "confirmed" });
    if (tx?.meta?.logMessages?.some((l) => l.includes("Instruction: VaultTransactionExecute"))) return s.signature;
  }
  return null;
}

function send(res: http.ServerResponse, code: number, body: Json): void {
  const b = JSON.stringify(body);
  res.writeHead(code, { "content-type": "application/json", "content-length": Buffer.byteLength(b) });
  res.end(b);
}

function readBody(req: http.IncomingMessage): Promise<Json> {
  return new Promise((resolve, reject) => {
    let size = 0;
    const chunks: Buffer[] = [];
    req.on("data", (c: Buffer) => {
      size += c.length;
      if (size > MAX_BODY) {
        reject(new BadRequest("too_large", "The request is too large."));
        req.destroy();
        return;
      }
      chunks.push(c);
    });
    req.on("end", () => {
      try {
        const v = JSON.parse(Buffer.concat(chunks).toString("utf8"));
        if (typeof v !== "object" || v === null || Array.isArray(v)) throw new Error("not an object");
        resolve(v as Json);
      } catch {
        reject(new BadRequest("bad_json", "The request is not a JSON object."));
      }
    });
    req.on("error", reject);
  });
}

export function createServer(chain: Chain): http.Server {
  return http.createServer(async (req, res) => {
    const url = new URL(req.url ?? "/", "http://proposer");
    try {
      if (req.method === "GET" && url.pathname === "/healthz") return send(res, 200, { ok: true });
      if (req.method === "POST" && url.pathname === "/build") return send(res, 200, await build(chain, await readBody(req)));
      if (req.method === "GET" && url.pathname === "/status") return send(res, 200, await status(chain, url.searchParams));
      return send(res, 404, { error: "not_found", sentence: "There is no such route." });
    } catch (e) {
      if (e instanceof BadRequest) return send(res, 400, { error: e.code, sentence: e.sentence });
      const msg = e instanceof Error ? e.message : String(e);
      if (msg.includes("Unable to find Multisig account")) {
        return send(res, 404, { error: "multisig_not_found", sentence: "No Squads multisig was found at this address." });
      }
      // The RPC URL may carry a key: never echo errors verbatim.
      console.error(`proposer: ${req.method} ${url.pathname} failed`);
      return send(res, 502, { error: "chain_error", sentence: "The chain could not be read." });
    }
  });
}

// The RPC URL is read at each use from MANDATE_SOLANA_RPC_URL_FILE (a
// mounted secret; trimmed; an empty file counts as absent), then from
// MANDATE_SOLANA_RPC_URL, then the public mainnet RPC. One Connection is
// kept per URL. The URL may carry a key: it is never logged.
export const PUBLIC_RPC = "https://api.mainnet-beta.solana.com";

export function rpcURL(env: NodeJS.ProcessEnv = process.env, read: (p: string) => string = (p) => readFileSync(p, "utf8")): string {
  const file = (env.MANDATE_SOLANA_RPC_URL_FILE ?? "").trim();
  if (file) {
    try {
      const v = read(file).trim();
      if (v) return v;
    } catch {
      // unreadable file: fall through to the variable, then the public RPC
    }
  }
  const v = (env.MANDATE_SOLANA_RPC_URL ?? "").trim();
  return v || PUBLIC_RPC;
}

export function liveChain(url: () => string = () => rpcURL()): Chain {
  let cached: { url: string; connection: Connection } | null = null;
  return {
    get connection(): Connection {
      const u = url();
      if (!cached || cached.url !== u) cached = { url: u, connection: new Connection(u, "confirmed") };
      return cached.connection;
    },
  };
}

if (require.main === module) {
  const port = Number(process.env.MANDATE_PROPOSER_PORT ?? "7070");
  const host = process.env.MANDATE_PROPOSER_HOST ?? "0.0.0.0";
  createServer(liveChain()).listen(port, host, () => {
    console.log(`proposer: listening on ${host}:${port}`);
  });
}
