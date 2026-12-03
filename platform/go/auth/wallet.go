package auth

// Sign in with a Solana wallet.
//
//  1. POST /auth/nonce {address} returns a message for the wallet to sign
//     (format below). The nonce is 16 random bytes; only its SHA-256 is
//     stored (wallet_nonces), with the address, issued-at and expiry.
//  2. The wallet signs the message's UTF-8 bytes (Wallet Standard
//     signMessage / solana:signIn); the page sends
//     POST /auth/verify {address, message, signature}, signature in base58
//     or base64.
//  3. The server checks the message is exactly one it issued for this
//     domain and address, the ed25519 signature against the address (the
//     address is the base58 public key), then spends the nonce (single use,
//     atomically) and starts a 7 day session (subject = address).
//
// The message, in the style of Sign-In With Solana (SIWS / EIP-4361), with
// "\n" line ends and no trailing newline:
//
//	<domain> wants you to sign in with your Solana account:
//	<address>
//
//	<statement>
//
//	URI: <uri>
//	Version: 1
//	Nonce: <32 lowercase hex characters>
//	Issued At: <RFC 3339 UTC, whole seconds, e.g. 2026-10-11T09:00:00Z>
//	Expiration Time: <RFC 3339 UTC, whole seconds>
//
// domain, statement and uri come from WalletConfig; the default statement is
// "Sign in to <Name>. This is not a transaction and costs nothing."

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// Routes of wallet sign-in. The write Middleware lets the three POSTs
// through unsigned (they are how a browser signs in or out); each refuses a
// foreign Origin itself.
const (
	PathNonce   = "/auth/nonce"
	PathVerify  = "/auth/verify"
	PathSignOut = "/auth/signout"
	PathSession = "/auth/session"
)

// NonceTTL is how long a sign-in message can be signed (default).
const NonceTTL = 5 * time.Minute

// Per-minute defaults of the wallet sign-in limits.
const (
	DefaultNoncePerIP       = 20
	DefaultNoncePerAddress  = 5
	DefaultVerifyPerIP      = 20
	DefaultVerifyPerAddress = 10
)

// Nonce is one issued sign-in, as stored: never the nonce itself.
type Nonce struct {
	Hash      []byte // SHA-256 of the nonce string
	Address   string
	IssuedAt  time.Time
	ExpiresAt time.Time
}

// NonceStore keeps issued sign-in nonces. PGStore implements it on
// wallet_nonces.
type NonceStore interface {
	PutNonce(ctx context.Context, n Nonce) error
	// UseNonce marks the nonce used if it is the one issued (same hash,
	// address, issued-at and expiry), unused and unexpired at now, and
	// reports whether it did. Two concurrent calls never both succeed.
	UseNonce(ctx context.Context, n Nonce, now time.Time) (bool, error)
	// DeleteNonces deletes every nonce issued to address.
	DeleteNonces(ctx context.Context, address string) (int64, error)
	// PruneNonces deletes expired nonces and returns how many.
	PruneNonces(ctx context.Context, now time.Time) (int64, error)
}

// WalletConfig is an app's wallet sign-in.
type WalletConfig struct {
	// Domain is the host the app is served on (e.g. "tare.example" or
	// "localhost:8787"). A message for another domain is refused.
	Domain string
	// Name is the app's name for the default statement (e.g. "Tare").
	Name string
	// Statement replaces the default sentence. One line.
	Statement string
	// URI is the app's address; default "https://" + Domain.
	URI string
	// TTL is how long a message can be signed; default NonceTTL.
	TTL time.Duration
	// TrustProxy reads the client IP for the limits from the last
	// X-Forwarded-For entry (the one the app's own proxy added). Leave it off
	// unless a proxy you run sets the header, or anyone can pick their IP.
	TrustProxy bool
	// Per-minute limits; 0 takes the Default* constant.
	NoncePerIP, NoncePerAddress, VerifyPerIP, VerifyPerAddress int
}

// WalletAuth serves wallet sign-in for a Guard.
type WalletAuth struct {
	g          *Guard
	cfg        WalletConfig
	nonces     NonceStore
	nonceIP    *keyed
	nonceAddr  *keyed
	verifyIP   *keyed
	verifyAddr *keyed
}

// NewWalletAuth turns wallet sign-in on for g. g's store must also be a
// NonceStore (PGStore is). Once on, a signed-in wallet's writes pass the
// write Middleware even when no bearer token is configured.
func NewWalletAuth(g *Guard, cfg WalletConfig) (*WalletAuth, error) {
	if g == nil || g.store == nil {
		return nil, errors.New("auth: wallet sign-in needs a guard with a session store")
	}
	ns, ok := g.store.(NonceStore)
	if !ok {
		return nil, errors.New("auth: the session store does not keep nonces (NonceStore)")
	}
	cfg.Domain = strings.TrimSpace(cfg.Domain)
	if cfg.Domain == "" || strings.ContainsAny(cfg.Domain, " \t\r\n") {
		return nil, errors.New("auth: WalletConfig.Domain is required and must be one word (a host)")
	}
	if cfg.Statement == "" {
		name := cfg.Name
		if name == "" {
			name = cfg.Domain
		}
		cfg.Statement = "Sign in to " + name + ". This is not a transaction and costs nothing."
	}
	if cfg.URI == "" {
		cfg.URI = "https://" + cfg.Domain
	}
	if strings.ContainsAny(cfg.Statement+cfg.URI, "\r\n") {
		return nil, errors.New("auth: WalletConfig.Statement and URI must be one line")
	}
	if cfg.TTL <= 0 {
		cfg.TTL = NonceTTL
	}
	def := func(v, d int) int {
		if v <= 0 {
			return d
		}
		return v
	}
	w := &WalletAuth{
		g: g, cfg: cfg, nonces: ns,
		nonceIP:    newKeyed(def(cfg.NoncePerIP, DefaultNoncePerIP), time.Minute),
		nonceAddr:  newKeyed(def(cfg.NoncePerAddress, DefaultNoncePerAddress), time.Minute),
		verifyIP:   newKeyed(def(cfg.VerifyPerIP, DefaultVerifyPerIP), time.Minute),
		verifyAddr: newKeyed(def(cfg.VerifyPerAddress, DefaultVerifyPerAddress), time.Minute),
	}
	g.wallet = w
	return w, nil
}

// Config is the configuration in force (defaults filled in).
func (w *WalletAuth) Config() WalletConfig { return w.cfg }

// RegisterRoutes mounts POST /auth/nonce, POST /auth/verify,
// POST /auth/signout and GET /auth/session (the same reply as
// GET /api/session: signed_in, subject, role, expires_at).
func (w *WalletAuth) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST "+PathNonce, w.Nonce)
	mux.HandleFunc("POST "+PathVerify, w.Verify)
	mux.HandleFunc("POST "+PathSignOut, w.g.signOut)
	mux.HandleFunc("GET "+PathSession, w.g.getSession)
}

// SignIn is the parts of a sign-in message.
type SignIn struct {
	Domain    string
	Address   string
	Statement string
	URI       string
	Nonce     string
	IssuedAt  time.Time
	ExpiresAt time.Time
}

const siwsHeader = " wants you to sign in with your Solana account:"

// Message is the exact text the wallet signs (format in the package
// comment above).
func (m SignIn) Message() string {
	var b strings.Builder
	b.WriteString(m.Domain + siwsHeader + "\n")
	b.WriteString(m.Address + "\n\n")
	b.WriteString(m.Statement + "\n\n")
	b.WriteString("URI: " + m.URI + "\n")
	b.WriteString("Version: 1\n")
	b.WriteString("Nonce: " + m.Nonce + "\n")
	b.WriteString("Issued At: " + m.IssuedAt.UTC().Format(time.RFC3339) + "\n")
	b.WriteString("Expiration Time: " + m.ExpiresAt.UTC().Format(time.RFC3339))
	return b.String()
}

// ErrMessageFormat is a message that is not in the sign-in format.
var ErrMessageFormat = errors.New("the signed text is not a sign-in message")

// ParseSignIn reads a message in the sign-in format. It checks the shape
// only; Message() of the result equals msg for a well-formed one.
func ParseSignIn(msg string) (SignIn, error) {
	lines := strings.Split(msg, "\n")
	if len(lines) != 10 || lines[2] != "" || lines[4] != "" || lines[6] != "Version: 1" {
		return SignIn{}, ErrMessageFormat
	}
	dom, ok := strings.CutSuffix(lines[0], siwsHeader)
	if !ok || dom == "" {
		return SignIn{}, ErrMessageFormat
	}
	field := func(line, name string) (string, bool) {
		v, ok := strings.CutPrefix(line, name+": ")
		return v, ok && v != ""
	}
	m := SignIn{Domain: dom, Address: lines[1], Statement: lines[3]}
	var iss, exp string
	var ok1, ok2, ok3, ok4 bool
	m.URI, ok1 = field(lines[5], "URI")
	m.Nonce, ok2 = field(lines[7], "Nonce")
	iss, ok3 = field(lines[8], "Issued At")
	exp, ok4 = field(lines[9], "Expiration Time")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return SignIn{}, ErrMessageFormat
	}
	var err1, err2 error
	m.IssuedAt, err1 = time.Parse(time.RFC3339, iss)
	m.ExpiresAt, err2 = time.Parse(time.RFC3339, exp)
	if err1 != nil || err2 != nil {
		return SignIn{}, ErrMessageFormat
	}
	return m, nil
}

// Why a verify is refused. The sentences are what the page shows.
var (
	ErrMessage   = errors.New("the signed message is not the one this app asked for; start again")
	ErrDomain    = errors.New("the message was made for another site; sign in from this app's own page")
	ErrExpired   = errors.New("the sign-in request has expired; start again")
	ErrNonce     = errors.New("the sign-in request was already used or is unknown; start again")
	ErrSignature = errors.New("the signature does not match the wallet")
)

// Sign-in error codes, the "code" field of a wallet route's error body. They
// are stable: clients branch on them, never on the sentence.
const (
	CodeExpired     = "expired"     // the sign-in message timed out; ask for a new nonce
	CodeNonce       = "nonce"       // the nonce was already used or never issued
	CodeSignature   = "signature"   // the signature does not match the address
	CodeDomain      = "domain"      // the message names another site
	CodeMessage     = "message"     // the message is not the one this app issued
	CodeFormat      = "format"      // the text is not a sign-in message at all
	CodeTooMany     = "too_many"    // rate limited; Retry-After says when
	CodeOrigin      = "origin"      // the request did not come from the app's own page
	CodeBadRequest  = "bad_request" // the body is not the expected JSON
	CodeAddress     = "address"     // not a Solana address
	CodeUnavailable = "unavailable" // the database did not answer; try again
	CodeInternal    = "internal"    // anything else on the server
)

// signInCode maps a check error to its code.
func signInCode(err error) string {
	switch {
	case errors.Is(err, ErrExpired):
		return CodeExpired
	case errors.Is(err, ErrNonce):
		return CodeNonce
	case errors.Is(err, ErrSignature):
		return CodeSignature
	case errors.Is(err, ErrDomain):
		return CodeDomain
	case errors.Is(err, ErrMessage):
		return CodeMessage
	case errors.Is(err, ErrMessageFormat):
		return CodeFormat
	case errors.Is(err, errStore):
		return CodeUnavailable
	}
	return CodeSignature
}

// DecodeAddress returns the 32-byte public key of a base58 Solana address.
func DecodeAddress(address string) (ed25519.PublicKey, error) {
	if address == "" || len(address) > 44 {
		return nil, errors.New("not a Solana address")
	}
	b, err := wallet.Base58Decode(address)
	if err != nil || len(b) != ed25519.PublicKeySize || wallet.Base58Encode(b) != address {
		return nil, errors.New("not a Solana address")
	}
	return ed25519.PublicKey(b), nil
}

// signatureCandidates are the 64-byte readings of sig as base58 or base64
// (standard or URL alphabet, padded or not). Every reading is tried: only a
// valid ed25519 signature passes, whichever encoding it came in.
func signatureCandidates(sig string) [][]byte {
	sig = strings.TrimSpace(sig)
	if sig == "" || len(sig) > 128 {
		return nil
	}
	var out [][]byte
	if b, err := wallet.Base58Decode(sig); err == nil && len(b) == ed25519.SignatureSize {
		out = append(out, b)
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(sig); err == nil && len(b) == ed25519.SignatureSize {
			out = append(out, b)
		}
	}
	return out
}

// VerifySignature checks an ed25519 signature (base58 or base64) of msg by
// the wallet at address.
func VerifySignature(address, msg, sig string) bool {
	pk, err := DecodeAddress(address)
	if err != nil {
		return false
	}
	for _, s := range signatureCandidates(sig) {
		if ed25519.Verify(pk, []byte(msg), s) {
			return true
		}
	}
	return false
}

func nonceHash(nonce string) []byte {
	h := sha256.Sum256([]byte(nonce))
	return h[:]
}

// clientIP is the caller's address for the limits.
func (w *WalletAuth) clientIP(r *http.Request) string {
	if w.cfg.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
				return ip
			}
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// limited answers 429 when k is full for key, and reports whether it did.
func limited(rw http.ResponseWriter, k *keyed, key string, now time.Time, what string) bool {
	ok, wait := k.hit(key, now)
	if ok {
		return false
	}
	secs := int(wait.Seconds()) + 1
	rw.Header().Set("Retry-After", strconv.Itoa(secs))
	writeErrCode(rw, http.StatusTooManyRequests, "too many sign-in attempts "+what+"; try again in "+strconv.Itoa(secs)+" s", CodeTooMany)
	return true
}

type nonceOut struct {
	Message   string    `json:"message"`
	Nonce     string    `json:"nonce"`
	IssuedAt  time.Time `json:"issued_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Nonce is POST /auth/nonce {address}: a fresh message for that wallet to
// sign. Limited per IP and per address.
func (w *WalletAuth) Nonce(rw http.ResponseWriter, r *http.Request) {
	if w.g.foreignOrigin(r) {
		writeErrCode(rw, http.StatusForbidden, "refused: sign in from the app's own page", CodeOrigin)
		return
	}
	now := w.g.now()
	if limited(rw, w.nonceIP, w.clientIP(r), now, "from this network") {
		return
	}
	var in struct {
		Address string `json:"address"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1024)).Decode(&in); err != nil {
		writeErrCode(rw, http.StatusBadRequest, "body must be {address: string}", CodeBadRequest)
		return
	}
	in.Address = strings.TrimSpace(in.Address)
	if _, err := DecodeAddress(in.Address); err != nil {
		writeErrCode(rw, http.StatusBadRequest, "that is not a Solana wallet address", CodeAddress)
		return
	}
	if limited(rw, w.nonceAddr, in.Address, now, "for this wallet") {
		return
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		writeErrCode(rw, http.StatusInternalServerError, "could not start a sign-in", CodeInternal)
		return
	}
	issued := now.UTC().Truncate(time.Second)
	m := SignIn{
		Domain: w.cfg.Domain, Address: in.Address, Statement: w.cfg.Statement, URI: w.cfg.URI,
		Nonce: hex.EncodeToString(raw[:]), IssuedAt: issued, ExpiresAt: issued.Add(w.cfg.TTL),
	}
	if err := w.nonces.PutNonce(r.Context(), Nonce{Hash: nonceHash(m.Nonce), Address: m.Address, IssuedAt: m.IssuedAt, ExpiresAt: m.ExpiresAt}); err != nil {
		writeErrCode(rw, http.StatusServiceUnavailable, "could not start a sign-in: the database did not answer", CodeUnavailable)
		return
	}
	writeJSON(rw, http.StatusOK, nonceOut{Message: m.Message(), Nonce: m.Nonce, IssuedAt: m.IssuedAt, ExpiresAt: m.ExpiresAt})
}

// check verifies a signed sign-in message and spends its nonce. It returns
// the address that signed in.
func (w *WalletAuth) check(ctx context.Context, address, msg, sig string, now time.Time) (string, error) {
	m, err := ParseSignIn(msg)
	if err != nil {
		return "", ErrMessage
	}
	if m.Domain != w.cfg.Domain {
		return "", ErrDomain
	}
	want := SignIn{
		Domain: w.cfg.Domain, Address: address, Statement: w.cfg.Statement, URI: w.cfg.URI,
		Nonce: m.Nonce, IssuedAt: m.IssuedAt, ExpiresAt: m.ExpiresAt,
	}
	if m.Address != address || want.Message() != msg {
		return "", ErrMessage
	}
	if !m.ExpiresAt.After(now) {
		return "", ErrExpired
	}
	if !VerifySignature(address, msg, sig) {
		return "", ErrSignature
	}
	// Last, so a bad signature cannot burn someone else's nonce. The update
	// also checks issued-at and expiry against what was issued.
	ok, err := w.nonces.UseNonce(ctx, Nonce{Hash: nonceHash(m.Nonce), Address: address, IssuedAt: m.IssuedAt, ExpiresAt: m.ExpiresAt}, now)
	if err != nil {
		return "", errStore
	}
	if !ok {
		return "", ErrNonce
	}
	return address, nil
}

// Verify is POST /auth/verify {address, message, signature}: on a good
// signature of an issued, unused, unexpired message it starts a session for
// the wallet and sets the cookie. Limited per IP and per address.
func (w *WalletAuth) Verify(rw http.ResponseWriter, r *http.Request) {
	if w.g.foreignOrigin(r) {
		writeErrCode(rw, http.StatusForbidden, "refused: sign in from the app's own page", CodeOrigin)
		return
	}
	now := w.g.now()
	if limited(rw, w.verifyIP, w.clientIP(r), now, "from this network") {
		return
	}
	var in struct {
		Address   string `json:"address"`
		Message   string `json:"message"`
		Signature string `json:"signature"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 8192)).Decode(&in); err != nil {
		writeErrCode(rw, http.StatusBadRequest, "body must be {address, message, signature}", CodeBadRequest)
		return
	}
	in.Address = strings.TrimSpace(in.Address)
	if _, err := DecodeAddress(in.Address); err != nil {
		writeErrCode(rw, http.StatusBadRequest, "that is not a Solana wallet address", CodeAddress)
		return
	}
	if limited(rw, w.verifyAddr, in.Address, now, "for this wallet") {
		return
	}
	subject, err := w.check(r.Context(), in.Address, in.Message, in.Signature, now)
	switch {
	case errors.Is(err, errStore):
		writeErrCode(rw, http.StatusServiceUnavailable, err.Error(), CodeUnavailable)
		return
	case err != nil:
		writeErrCode(rw, http.StatusUnauthorized, err.Error(), signInCode(err))
		return
	}
	role := RoleUser
	if w.g.IsAdminWallet(subject) {
		role = RoleAdmin // recorded; Identify re-reads the admin set on every request
	}
	if sess := w.g.startSession(rw, r, subject, role, now); sess != nil {
		writeJSON(rw, http.StatusOK, w.g.state(sess))
	}
}
