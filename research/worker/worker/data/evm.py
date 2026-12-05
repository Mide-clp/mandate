"""EVM contract checks over a public JSON-RPC, no key: owner(), the EIP-1967
proxy slots, and which privileged functions the deployed bytecode carries.

Function selectors are the first four bytes of Keccak-256 of the signature.
hashlib's sha3_256 is the NIST variant (different padding), so Keccak-256 is
implemented here; test_data_tools checks it against known selectors."""
from __future__ import annotations

_RC = [0x0000000000000001, 0x0000000000008082, 0x800000000000808A, 0x8000000080008000, 0x000000000000808B,
       0x0000000080000001, 0x8000000080008081, 0x8000000000008009, 0x000000000000008A, 0x0000000000000088,
       0x0000000080008009, 0x000000008000000A, 0x000000008000808B, 0x800000000000008B, 0x8000000000008089,
       0x8000000000008003, 0x8000000000008002, 0x8000000000000080, 0x000000000000800A, 0x800000008000000A,
       0x8000000080008081, 0x8000000000008080, 0x0000000080000001, 0x8000000080008008]
_ROT = [[0, 36, 3, 41, 18], [1, 44, 10, 45, 2], [62, 6, 43, 15, 61], [28, 55, 25, 21, 56], [27, 20, 39, 8, 14]]
_M = (1 << 64) - 1


def _rol(v: int, n: int) -> int:
    n %= 64
    return ((v << n) | (v >> (64 - n))) & _M if n else v


def _f(a: list[list[int]]) -> None:
    for rc in _RC:
        c = [a[x][0] ^ a[x][1] ^ a[x][2] ^ a[x][3] ^ a[x][4] for x in range(5)]
        d = [c[(x - 1) % 5] ^ _rol(c[(x + 1) % 5], 1) for x in range(5)]
        for x in range(5):
            for y in range(5):
                a[x][y] ^= d[x]
        b = [[0] * 5 for _ in range(5)]
        for x in range(5):
            for y in range(5):
                b[y][(2 * x + 3 * y) % 5] = _rol(a[x][y], _ROT[x][y])
        for x in range(5):
            for y in range(5):
                a[x][y] = b[x][y] ^ ((~b[(x + 1) % 5][y]) & b[(x + 2) % 5][y])
        a[0][0] ^= rc


def keccak256(data: bytes) -> bytes:
    rate = 136
    msg = bytearray(data) + b"\x01"
    while len(msg) % rate:
        msg += b"\x00"
    msg[-1] |= 0x80
    a = [[0] * 5 for _ in range(5)]
    for off in range(0, len(msg), rate):
        block = msg[off:off + rate]
        for i in range(rate // 8):
            a[i % 5][i // 5] ^= int.from_bytes(block[i * 8:i * 8 + 8], "little")
        _f(a)
    out = b"".join(a[i % 5][i // 5].to_bytes(8, "little") for i in range(4))
    return out


def selector(signature: str) -> str:
    return keccak256(signature.encode()).hex()[:8]


# Privileged functions worth naming when the bytecode carries them. Their
# presence is a capability, not proof of use: the report says "can", and
# who may call them is the owner or role holder.
PRIVILEGED: dict[str, list[str]] = {
    "mint": ["mint(address,uint256)", "mint(uint256)", "mintTo(address,uint256)", "issue(uint256)"],
    "pause": ["pause()", "unpause()"],
    "blacklist": ["blacklist(address)", "addBlackList(address)", "addToBlacklist(address)", "setBlacklist(address,bool)",
                  "blockAccount(address)", "freeze(address)"],
    "fee_or_tax_change": ["setFee(uint256)", "setTaxFee(uint256)", "setFees(uint256,uint256)", "setSellFee(uint256)",
                          "setBuyFee(uint256)", "updateFees(uint256,uint256)"],
    "max_tx_or_wallet": ["setMaxTxAmount(uint256)", "setMaxWalletSize(uint256)", "setMaxWallet(uint256)"],
    "trading_switch": ["enableTrading()", "openTrading()", "setTradingEnabled(bool)"],
    "upgrade": ["upgradeTo(address)", "upgradeToAndCall(address,bytes)"],
    "ownership": ["transferOwnership(address)", "renounceOwnership()"],
}
_SELECTORS = {name: [(sig, selector(sig)) for sig in sigs] for name, sigs in PRIVILEGED.items()}

OWNER_CALLS = {"owner()": selector("owner()"), "getOwner()": selector("getOwner()")}
# EIP-1967: keccak("eip1967.proxy.implementation") - 1 and the admin slot.
IMPL_SLOT = "0x360894a13ba1a3210667c828492db98dca3e2076cc3735a920a3ca505d382bbc"
ADMIN_SLOT = "0xb53127684a568b3173ae13b9f8a6016e243e63b6e8ee1178d6a717850b5d6103"
ZERO_ADDR = "0x" + "0" * 40


def scan_bytecode(code_hex: str) -> dict[str, list[str]]:
    """The privileged functions whose selector appears as a PUSH4 operand in
    the code (0x63 then the four bytes): how a dispatcher compares them."""
    code = (code_hex or "").lower().removeprefix("0x")
    found: dict[str, list[str]] = {}
    for name, sels in _SELECTORS.items():
        hits = [sig for sig, sel in sels if ("63" + sel) in code]
        if hits:
            found[name] = hits
    return found


def word_to_address(word: str | None) -> str | None:
    """The address in a 32-byte return word, None when empty or zero."""
    w = (word or "").lower().removeprefix("0x")
    if len(w) < 40:
        return None
    addr = "0x" + w[-40:]
    return None if addr == ZERO_ADDR else addr
