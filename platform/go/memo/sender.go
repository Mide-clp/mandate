package memo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/datadir"
	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/longtail-platform/go/wallet/hotkey"
)

// FeeLamports is what one memo costs: Solana's base fee for one signature. The Sender adds no priority fee.
const FeeLamports = 5000

// Errors a Sender returns before anything is signed or sent.
var (
	ErrNoKey      = errors.New("memo: no key yet (the key file is missing or empty)")
	ErrDailyCap   = errors.New("memo: today's memos are used up")
	ErrLowBalance = errors.New("memo: the key's balance does not cover the fee and the reserve")
	ErrCluster    = errors.New("memo: the RPC serves another cluster than the one configured")
)

// Config is one app's memo signer.
type Config struct {
	// KeyFile is the keypair (the 64-byte JSON array solana-keygen writes, mode 600). It is checked before each
	// send and reloaded when it changed. An empty file means no key yet (ErrNoKey).
	KeyFile string
	// Create makes the key file on first use when it is missing, logging only its address to fund.
	Create bool
	// RPC gives the RPC URL at each send (say func() string { return clients.SecretValue("SOLANA_RPC_URL") }),
	// so a changed URL file is picked up; it may hold an API key and is never logged.
	RPC func() string
	// Cluster is the cluster the key is meant for: Localnet, Devnet or Mainnet. The RPC's genesis hash must agree,
	// so a key meant for devnet never signs on mainnet through a wrong URL.
	Cluster string
	// MaxPerDay is how many memos may be sent per UTC day (default 24). The count is kept in CapFile, so a restart
	// does not reset it.
	MaxPerDay int
	// CapFile keeps the day's count (default $DATA_DIR/memo-cap-<address>.json).
	CapFile string
	// ReserveLamports stays in the wallet: a send needs at least FeeLamports plus this (default 0).
	ReserveLamports uint64
	// Poll is the wait between status checks while a memo lands (2 s when zero).
	Poll time.Duration
	// Log gets one line per memo sent (default slog.Default()).
	Log *slog.Logger
}

// Sender sends memos for one app. It is safe for concurrent use; sends go one at a time.
type Sender struct {
	cfg Config

	mu       sync.Mutex
	key      *hotkey.Signer
	keyStamp string
	url      string
	rpc      node
	dial     func(url string) node // tests swap in a fake cluster
}

// node is what the Sender asks of an RPC (wallet.Client has it).
type node interface {
	RPC
	GetBalance(ctx context.Context, owner wallet.PublicKey) (uint64, error)
	Call(ctx context.Context, method string, params any, out any) error
}

// Sent is a memo that landed, with the link to show for it.
type Sent struct {
	Landed
	Memo     string
	Signer   string
	Cluster  string
	Explorer string
}

// NewSender checks the configuration; it touches neither the key nor the RPC until the first call.
func NewSender(cfg Config) (*Sender, error) {
	switch cfg.Cluster {
	case Localnet, Devnet, Mainnet:
	default:
		return nil, fmt.Errorf("memo: cluster %q; use localnet, devnet or mainnet-beta", cfg.Cluster)
	}
	if cfg.KeyFile == "" || cfg.RPC == nil {
		return nil, errors.New("memo: KeyFile and RPC are required")
	}
	if cfg.MaxPerDay <= 0 {
		cfg.MaxPerDay = 24
	}
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	return &Sender{cfg: cfg, dial: func(u string) node { return wallet.NewClient(u, nil) }}, nil
}

// load brings the key and the RPC up to date with the files; callers hold s.mu.
func (s *Sender) load(ctx context.Context) error {
	st, err := os.Stat(s.cfg.KeyFile)
	switch {
	case errors.Is(err, os.ErrNotExist) && !s.cfg.Create:
		s.key = nil
		return ErrNoKey
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("memo: key file: %w", err)
	}
	stamp := ""
	if st != nil {
		stamp = fmt.Sprintf("%d|%d|%v", st.Size(), st.ModTime().UnixNano(), st.Mode())
	}
	if s.key == nil || stamp != s.keyStamp {
		key, _, err := hotkey.Ensure(s.cfg.KeyFile, s.cfg.Log)
		if errors.Is(err, datadir.ErrEmptyKeyFile) {
			s.key = nil
			return ErrNoKey
		}
		if err != nil {
			return fmt.Errorf("memo: key: %w", err)
		}
		if err := key.SelfCheck(); err != nil {
			return err
		}
		if st, err = os.Stat(s.cfg.KeyFile); err == nil {
			stamp = fmt.Sprintf("%d|%d|%v", st.Size(), st.ModTime().UnixNano(), st.Mode())
		}
		s.key, s.keyStamp = key, stamp
	}
	u := strings.TrimSpace(s.cfg.RPC())
	if u == "" {
		return errors.New("memo: no RPC URL")
	}
	if u != s.url || s.rpc == nil {
		rpc := s.dial(u)
		var h string
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		err := rpc.Call(cctx, "getGenesisHash", []any{}, &h)
		cancel()
		if err != nil {
			return fmt.Errorf("memo: rpc: %s", clients.RedactText(err.Error()))
		}
		got, err := ClusterOf(h, u)
		if err != nil {
			return fmt.Errorf("memo: %s", clients.RedactText(err.Error()))
		}
		if got != s.cfg.Cluster {
			return fmt.Errorf("%w: configured %s, the RPC serves %s", ErrCluster, s.cfg.Cluster, got)
		}
		s.url, s.rpc = u, rpc
	}
	return nil
}

// Address is the key's public address (the one to fund), or ErrNoKey.
func (s *Sender) Address(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.load(ctx); err != nil {
		return "", err
	}
	return s.key.PublicKey().String(), nil
}

// Status is what an Ops page shows about the signer.
type Status struct {
	Address    string  `json:"address"`
	Cluster    string  `json:"cluster"`
	BalanceSOL float64 `json:"balance_sol"`
	SentToday  int     `json:"sent_today"`
	MaxPerDay  int     `json:"max_per_day"`
	MemosLeft  uint64  `json:"memos_the_balance_pays_for"`
}

// Status reads the balance and today's count. It sends nothing.
func (s *Sender) Status(ctx context.Context) (*Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.load(ctx); err != nil {
		return nil, err
	}
	bal, err := s.rpc.GetBalance(ctx, s.key.PublicKey())
	if err != nil {
		return nil, fmt.Errorf("memo: balance: %s", clients.RedactText(err.Error()))
	}
	n, err := s.counter().today(time.Now())
	if err != nil {
		return nil, err
	}
	left := uint64(0)
	if bal > s.cfg.ReserveLamports {
		left = (bal - s.cfg.ReserveLamports) / FeeLamports
	}
	return &Status{Address: s.key.PublicKey().String(), Cluster: s.cfg.Cluster, BalanceSOL: float64(bal) / wallet.LamportsPerSOL,
		SentToday: n, MaxPerDay: s.cfg.MaxPerDay, MemosLeft: left}, nil
}

// Send writes one memo and waits for it to land (bound the wait with ctx). Before signing it checks the memo
// (printable UTF-8, 1 to MaxMemoBytes), today's count against MaxPerDay and the balance against the fee plus
// the reserve. The day's count goes up before anything is signed (a failed simulation counts too), so a crash or a loop in the caller never under-counts. sent, when
// not nil, is called with the signature and its blockhash's last valid height before the first broadcast:
// store both, so Recheck can settle the memo after a crash. On ErrExpired the memo did not land and cost
// nothing; sending it again is a new call, counted again.
func (s *Sender) Send(ctx context.Context, memo string, sent func(sig string, lastValid uint64)) (*Sent, error) {
	if err := checkText(memo); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.load(ctx); err != nil {
		return nil, err
	}
	now := time.Now()
	cnt := s.counter()
	n, err := cnt.today(now)
	if err != nil {
		return nil, err
	}
	if n >= s.cfg.MaxPerDay {
		return nil, fmt.Errorf("%w (%d of %d)", ErrDailyCap, n, s.cfg.MaxPerDay)
	}
	me := s.key.PublicKey()
	bal, err := s.rpc.GetBalance(ctx, me)
	if err != nil {
		return nil, fmt.Errorf("memo: balance: %s", clients.RedactText(err.Error()))
	}
	if bal < FeeLamports+s.cfg.ReserveLamports {
		return nil, fmt.Errorf("%w: %s holds %d lamports, a memo needs %d plus %d kept", ErrLowBalance, me, bal, FeeLamports, s.cfg.ReserveLamports)
	}
	// Count it before anything can go out; a count that cannot be saved stops the send.
	if err := cnt.add(now); err != nil {
		return nil, fmt.Errorf("memo: the day's count could not be saved, so nothing was sent: %w", err)
	}
	pub := &Publisher{RPC: s.rpc, Signer: s.key, Poll: s.cfg.Poll}
	landed, err := pub.Send(ctx, memo, sent)
	if err != nil {
		if errors.Is(err, ErrExpired) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		return nil, fmt.Errorf("memo: %s", clients.RedactText(err.Error()))
	}
	out := &Sent{Landed: *landed, Memo: memo, Signer: me.String(), Cluster: s.cfg.Cluster,
		Explorer: Explorer(landed.Signature, s.cfg.Cluster, s.url)}
	s.cfg.Log.Info("memo landed", "signature", out.Signature, "cluster", out.Cluster, "slot", out.Slot)
	return out, nil
}

func checkText(m string) error {
	if len(m) == 0 || len(m) > MaxMemoBytes {
		return fmt.Errorf("memo: %d bytes; it must be 1 to %d", len(m), MaxMemoBytes)
	}
	if !utf8.ValidString(m) {
		return errors.New("memo: not UTF-8")
	}
	for _, r := range m {
		if r < 0x20 || r == 0x7f {
			return errors.New("memo: holds a control character")
		}
	}
	return nil
}

// Explorer is the page that shows a memo's transaction: Solscan for mainnet and devnet, the Solana Explorer
// pointed at the RPC for a local validator.
func Explorer(sig, cluster, rpcURL string) string {
	if sig == "" {
		return ""
	}
	switch cluster {
	case Devnet:
		return "https://solscan.io/tx/" + url.PathEscape(sig) + "?cluster=devnet"
	case Localnet:
		u := "http://127.0.0.1:8899"
		if p, err := url.Parse(rpcURL); err == nil && p.Host != "" {
			u = p.Scheme + "://" + p.Host
		}
		return "https://explorer.solana.com/tx/" + url.PathEscape(sig) + "?cluster=custom&customUrl=" + url.QueryEscape(u)
	}
	return "https://solscan.io/tx/" + url.PathEscape(sig)
}

// counter keeps the day's count in a small file next to the app's data.
type counter struct{ path string }

func (s *Sender) counter() counter {
	p := s.cfg.CapFile
	if p == "" {
		p = filepath.Join(datadir.Dir(), "memo-cap-"+s.key.PublicKey().String()+".json")
	}
	return counter{p}
}

type dayCount struct {
	Day  string `json:"day"`
	Sent int    `json:"sent"`
}

func (c counter) read() (dayCount, error) {
	var d dayCount
	b, err := os.ReadFile(c.path)
	if errors.Is(err, os.ErrNotExist) {
		return d, nil
	}
	if err != nil {
		return d, fmt.Errorf("memo: cap file: %w", err)
	}
	if err := json.Unmarshal(b, &d); err != nil {
		// A damaged count must not open the tap: refuse until someone looks.
		return d, fmt.Errorf("memo: cap file %s is damaged; fix or delete it: %w", c.path, err)
	}
	return d, nil
}

func (c counter) today(now time.Time) (int, error) {
	d, err := c.read()
	if err != nil {
		return 0, err
	}
	if d.Day != now.UTC().Format("2006-01-02") {
		return 0, nil
	}
	return d.Sent, nil
}

func (c counter) add(now time.Time) error {
	d, err := c.read()
	if err != nil {
		return err
	}
	day := now.UTC().Format("2006-01-02")
	if d.Day != day {
		d = dayCount{Day: day}
	}
	d.Sent++
	b, _ := json.Marshal(d)
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}
