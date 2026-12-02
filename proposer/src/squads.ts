// Pure helpers: no network, no key. Tested in test/squads.test.ts.
import { PublicKey, VersionedMessage } from "@solana/web3.js";
import * as multisig from "@sqds/multisig";

export const PROGRAM_ID = multisig.PROGRAM_ID;

/**
 * Converts a compiled Solana message (legacy or v0, wire bytes) into the
 * Squads v4 compact TransactionMessage bytes, keeping its key order and
 * compiled instructions exactly. The SDK's
 * transactionMessageToMultisigTransactionMessageBytes recompiles from
 * instructions, which can reorder keys; the core compares the embedded
 * message with its own field by field, so the order must be kept.
 */
export function wireMessageToSquadsBytes(wire: Uint8Array): { bytes: Uint8Array; payer: PublicKey } {
  const msg = VersionedMessage.deserialize(wire);
  const h = msg.header;
  const keys = msg.staticAccountKeys;
  if (keys.length === 0) throw new BadRequest("message_empty", "The message has no accounts.");
  const [bytes] = multisig.types.transactionMessageBeet.serialize({
    numSigners: h.numRequiredSignatures,
    numWritableSigners: h.numRequiredSignatures - h.numReadonlySignedAccounts,
    numWritableNonSigners: keys.length - h.numRequiredSignatures - h.numReadonlyUnsignedAccounts,
    accountKeys: keys,
    instructions: msg.compiledInstructions.map((ix) => ({
      programIdIndex: ix.programIdIndex,
      accountIndexes: Array.from(ix.accountKeyIndexes),
      data: Array.from(ix.data),
    })),
    addressTableLookups: msg.addressTableLookups.map((l) => ({
      accountKey: l.accountKey,
      writableIndexes: Array.from(l.writableIndexes),
      readonlyIndexes: Array.from(l.readonlyIndexes),
    })),
  });
  return { bytes: Uint8Array.from(bytes), payer: keys[0] };
}

export class BadRequest extends Error {
  constructor(readonly code: string, readonly sentence: string) {
    super(code);
  }
}

export function parseKey(v: unknown, field: string): PublicKey {
  if (typeof v !== "string" || v.length < 32 || v.length > 44) {
    throw new BadRequest(`bad_${field}`, `The ${field} is not an address.`);
  }
  try {
    return new PublicKey(v);
  } catch {
    throw new BadRequest(`bad_${field}`, `The ${field} is not an address.`);
  }
}

export function parseVaultIndex(v: unknown): number {
  if (typeof v !== "number" || !Number.isInteger(v) || v < 0 || v > 255) {
    throw new BadRequest("bad_vault_index", "The vault index must be a whole number from 0 to 255.");
  }
  return v;
}

export function parseIndex(v: unknown): bigint {
  if (typeof v !== "string" || !/^[0-9]{1,20}$/.test(v)) {
    throw new BadRequest("bad_index", "The index must be a whole number.");
  }
  const n = BigInt(v);
  if (n < 1n || n > 0xffff_ffff_ffff_ffffn) throw new BadRequest("bad_index", "The index is out of range.");
  return n;
}

export function parseMessage(v: unknown): Uint8Array {
  if (typeof v !== "string" || v.length === 0 || v.length > 4096 || !/^[A-Za-z0-9+/]+={0,2}$/.test(v)) {
    throw new BadRequest("bad_message", "The message is not base64.");
  }
  return Uint8Array.from(Buffer.from(v, "base64"));
}

/** Status words of the proposer API, from the SDK's ProposalStatus kind. */
export function statusWord(kind: string): string {
  switch (kind) {
    case "Draft":
      return "draft";
    case "Active":
      return "active";
    case "Rejected":
      return "rejected";
    case "Approved":
      return "approved";
    case "Executing":
      return "approved";
    case "Executed":
      return "executed";
    case "Cancelled":
      return "cancelled";
  }
  return "none";
}
