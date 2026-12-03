// Pure tests: no network. Keys are generated at test time.
import { test } from "node:test";
import assert from "node:assert/strict";
import { Keypair, PublicKey, TransactionMessage } from "@solana/web3.js";
import { createTransferCheckedInstruction, getAssociatedTokenAddressSync } from "@solana/spl-token";
import * as multisig from "@sqds/multisig";
import http from "node:http";
import { BadRequest, parseIndex, parseKey, parseMessage, parseVaultIndex, statusWord, wireMessageToSquadsBytes } from "../src/squads";
import { createServer } from "../src/server";

function transferMessage(vault: PublicKey) {
  const mint = Keypair.generate().publicKey;
  const dest = Keypair.generate().publicKey;
  const src = getAssociatedTokenAddressSync(mint, vault, true);
  const dst = getAssociatedTokenAddressSync(mint, dest, true);
  const ix = createTransferCheckedInstruction(src, mint, dst, vault, 41_000_000_000_000n, 9);
  return new TransactionMessage({ payerKey: vault, recentBlockhash: PublicKey.default.toBase58(), instructions: [ix] }).compileToLegacyMessage();
}

test("wire message converts to the Squads compact form, keeping order", () => {
  const ms = Keypair.generate().publicKey;
  const [vault] = multisig.getVaultPda({ multisigPda: ms, index: 0 });
  const msg = transferMessage(vault);
  const { bytes, payer } = wireMessageToSquadsBytes(msg.serialize());
  assert.ok(payer.equals(vault));
  const [decoded] = multisig.types.transactionMessageBeet.deserialize(Buffer.from(bytes));
  assert.equal(decoded.numSigners, 1);
  assert.equal(decoded.numWritableSigners, 1);
  assert.equal(decoded.numWritableNonSigners, 2);
  assert.deepEqual(decoded.accountKeys.map((k) => k.toBase58()), msg.accountKeys.map((k) => k.toBase58()));
  assert.equal(decoded.instructions.length, 1);
  assert.deepEqual(Array.from(decoded.instructions[0].data), Array.from(msg.compiledInstructions[0].data));
  assert.deepEqual(Array.from(decoded.instructions[0].accountIndexes), Array.from(msg.compiledInstructions[0].accountKeyIndexes));
});

test("input validation", () => {
  assert.throws(() => parseKey("nope", "multisig"), BadRequest);
  assert.throws(() => parseKey(42, "multisig"), BadRequest);
  assert.ok(parseKey(Keypair.generate().publicKey.toBase58(), "creator"));
  assert.throws(() => parseVaultIndex(256), BadRequest);
  assert.throws(() => parseVaultIndex(1.5), BadRequest);
  assert.equal(parseVaultIndex(0), 0);
  assert.throws(() => parseIndex("0"), BadRequest);
  assert.throws(() => parseIndex("-1"), BadRequest);
  assert.equal(parseIndex("7"), 7n);
  assert.throws(() => parseMessage("not base64!"), BadRequest);
  assert.throws(() => parseMessage("A".repeat(5000)), BadRequest);
  assert.equal(statusWord("Executed"), "executed");
  assert.equal(statusWord("Other"), "none");
});

function request(server: http.Server, method: string, path: string, body?: unknown): Promise<{ code: number; json: any }> {
  return new Promise((resolve, reject) => {
    const addr = server.address() as { port: number };
    const req = http.request({ host: "127.0.0.1", port: addr.port, method, path, headers: { "content-type": "application/json" } }, (res) => {
      let s = "";
      res.on("data", (c) => (s += c));
      res.on("end", () => resolve({ code: res.statusCode ?? 0, json: JSON.parse(s) }));
    });
    req.on("error", reject);
    if (body !== undefined) req.write(typeof body === "string" ? body : JSON.stringify(body));
    req.end();
  });
}

test("server refuses a message not paid by the vault, before any chain call", async () => {
  let called = false;
  const connection = new Proxy({}, { get: () => { called = true; throw new Error("no chain in tests"); } }) as any;
  const server = createServer({ connection }).listen(0, "127.0.0.1");
  await new Promise((r) => server.once("listening", r));
  try {
    const ms = Keypair.generate().publicKey;
    const notVault = Keypair.generate().publicKey;
    const msg = transferMessage(notVault);
    const r = await request(server, "POST", "/build", {
      multisig: ms.toBase58(), vault_index: 0, creator: Keypair.generate().publicKey.toBase58(),
      message_base64: Buffer.from(msg.serialize()).toString("base64"),
    });
    assert.equal(r.code, 400);
    assert.equal(r.json.error, "payer_not_vault");
    assert.equal((await request(server, "POST", "/build", "[1,2]")).json.error, "bad_json");
    assert.equal((await request(server, "GET", "/status?multisig=x&index=1")).code, 400);
    assert.equal((await request(server, "GET", "/healthz")).json.ok, true);
    assert.equal((await request(server, "GET", "/nope")).code, 404);
    assert.equal(called, false);
  } finally {
    server.close();
  }
});

import { rpcURL, PUBLIC_RPC } from "../src/server";

test("rpcURL reads the file at each use, trims it, and treats empty as absent", () => {
  let content = "  https://rpc.example.test/?k=placeholder \n";
  const read = () => content;
  const env = { MANDATE_SOLANA_RPC_URL_FILE: "/run/secrets/solana_rpc_url" } as NodeJS.ProcessEnv;
  assert.equal(rpcURL(env, read), "https://rpc.example.test/?k=placeholder");
  content = "\n";
  assert.equal(rpcURL(env, read), PUBLIC_RPC);
  assert.equal(rpcURL({ ...env, MANDATE_SOLANA_RPC_URL: "https://other.example.test" } as NodeJS.ProcessEnv, read), "https://other.example.test");
  assert.equal(rpcURL({} as NodeJS.ProcessEnv), PUBLIC_RPC);
});

import { AddressLookupTableAccount, SystemProgram, VersionedTransaction } from "@solana/web3.js";

// A swap-shaped vault message: v0 with a lookup table, as the core sends it.
function v0Message(vault: PublicKey) {
  const loaded = Array.from({ length: 6 }, () => Keypair.generate().publicKey);
  const table = new AddressLookupTableAccount({
    key: Keypair.generate().publicKey,
    state: { deactivationSlot: BigInt("18446744073709551615"), lastExtendedSlot: 0, lastExtendedSlotStartIndex: 0, addresses: loaded },
  });
  const ix = { programId: Keypair.generate().publicKey, data: Buffer.from([1, 2, 3]),
    keys: [{ pubkey: vault, isSigner: true, isWritable: true }, ...loaded.map((pubkey, i) => ({ pubkey, isSigner: false, isWritable: i % 2 === 0 }))] };
  return new TransactionMessage({ payerKey: vault, recentBlockhash: PublicKey.default.toBase58(), instructions: [ix] }).compileToV0Message([table]);
}

test("a v0 message keeps its lookup tables in the Squads form", () => {
  const ms = Keypair.generate().publicKey;
  const [vault] = multisig.getVaultPda({ multisigPda: ms, index: 0 });
  const msg = v0Message(vault);
  assert.equal(msg.addressTableLookups.length, 1);
  const { bytes } = wireMessageToSquadsBytes(msg.serialize());
  const [decoded] = multisig.types.transactionMessageBeet.deserialize(Buffer.from(bytes));
  assert.equal(decoded.addressTableLookups.length, 1);
  const l = decoded.addressTableLookups[0];
  assert.ok(l.accountKey.equals(msg.addressTableLookups[0].accountKey));
  assert.deepEqual(Array.from(l.writableIndexes), Array.from(msg.addressTableLookups[0].writableIndexes));
  assert.deepEqual(Array.from(l.readonlyIndexes), Array.from(msg.addressTableLookups[0].readonlyIndexes));
  assert.deepEqual(decoded.accountKeys.map((k) => k.toBase58()), msg.staticAccountKeys.map((k) => k.toBase58()));
});

test("split builds the vault transaction and the proposal apart", async () => {
  const ms = Keypair.generate().publicKey;
  const [vault] = multisig.getVaultPda({ multisigPda: ms, index: 0 });
  const creator = Keypair.generate().publicKey;
  const [data] = multisig.accounts.Multisig.fromArgs({ createKey: Keypair.generate().publicKey, configAuthority: PublicKey.default,
    threshold: 1, timeLock: 0, transactionIndex: 4, staleTransactionIndex: 0, rentCollector: null, bump: 255,
    members: [{ key: creator, permissions: { mask: 1 } }] }).serialize();
  const connection = {
    getAccountInfo: async () => ({ data, owner: multisig.PROGRAM_ID, lamports: 1, executable: false }),
    getLatestBlockhash: async () => ({ blockhash: SystemProgram.programId.toBase58(), lastValidBlockHeight: 1 }),
  } as any;
  const server = createServer({ connection }).listen(0, "127.0.0.1");
  await new Promise((r) => server.once("listening", r));
  try {
    const body = { multisig: ms.toBase58(), vault_index: 0, creator: creator.toBase58(), message_base64: Buffer.from(v0Message(vault).serialize()).toString("base64") };
    const names = (b64: string) => {
      const tx = VersionedTransaction.deserialize(Buffer.from(b64, "base64"));
      return tx.message.compiledInstructions.map((ix) => Buffer.from(ix.data.slice(0, 8)).toString("hex"));
    };
    const vtc = multisig.generated.vaultTransactionCreateInstructionDiscriminator;
    const pc = multisig.generated.proposalCreateInstructionDiscriminator;
    const hex = (d: number[]) => Buffer.from(d).toString("hex");
    const one = await request(server, "POST", "/build", body);
    assert.equal(one.code, 200);
    assert.equal(one.json.transaction_index, 5);
    assert.equal(one.json.propose_transaction_base64, undefined);
    assert.deepEqual(names(one.json.transaction_base64), [hex(vtc), hex(pc)]);
    const two = await request(server, "POST", "/build", { ...body, split: true });
    assert.equal(two.code, 200);
    assert.deepEqual(names(two.json.transaction_base64), [hex(vtc)]);
    assert.deepEqual(names(two.json.propose_transaction_base64), [hex(pc)]);
  } finally {
    server.close();
  }
});
