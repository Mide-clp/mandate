package notes

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mide-clp/longtail-platform/go/clients"
)

// Notes for signed-in wallets (PLAN-v3 M3 and M5; coordinator, 5 Dec): a
// wallet's owner, signed in with it, who opens its Holdings is added to
// mandate.owner_wallet (internal/holdings), and the analyst's pass starts a
// note on each of its judged holdings (up to 12) without a note from the
// last 24 hours. A note is the coin's note, shared by every wallet for 24
// hours, and never holds the wallet's address.
//
// Fair use: each wallet is passed at most once in 24 hours; at most
// OwnersPerDay owner wallets are passed a UTC day; and every note still
// goes through canQueue (the notes' daily count, the daily AI limit, the
// provider-refusal guard, Stop everything) and the notes' own CoinGecko
// allowance. A wallet whose owner has not signed in for OwnerFor is passed
// no more and removed.

// OwnerFor is how long after the owner's latest visit, signed in, a wallet
// keeps getting notes.
const OwnerFor = 7 * 24 * time.Hour

// OwnerEvery is how often the analyst passes the owners' wallets (the
// "owner_notes" loop in cmd/mandate). Holdings tells an owner their notes
// come "within the hour", which holds while this is well under an hour.
const OwnerEvery = 15 * time.Minute

// DefaultOwnersPerDay is how many owner wallets are passed a day when
// MANDATE_NOTES_WALLETS_PER_DAY is not set.
const DefaultOwnersPerDay = 10

// Kinds of the latest owner pass.
const (
	PassOK      = "ok"      // notes may start
	PassFull    = "full"    // the day's owner wallets are passed
	PassDay     = "day"     // the day's notes or AI limit is used
	PassRefused = "refused" // the AI provider turns notes away
	PassOff     = "off"     // no keys, Stop everything, a snapshot copy
)

// Owner is one signed-in wallet as stored.
type Owner struct {
	Short    string
	AddedAt  time.Time
	SignedAt time.Time
	PassedAt *time.Time
	Queued   int
}

// OwnerPass is the analyst's latest pass over the owners' wallets.
type OwnerPass struct {
	At          time.Time
	Kind        string
	PerDay      int
	PassedToday int
	Every       time.Duration
}

// AddOwner records a wallet its owner opened while signed in with it, or
// moves its latest visit to at. Only internal/holdings calls it, and only
// when the signed-in wallet is the address.
func (d DB) AddOwner(ctx context.Context, address string, at time.Time) error {
	_, err := d.Pool.Exec(ctx, `insert into mandate.owner_wallet (wallet_hash, address, wallet_short, added_at, signed_at)
		values ($1, $2, $3, $4, $4)
		on conflict (wallet_hash) do update set signed_at = greatest(mandate.owner_wallet.signed_at, excluded.signed_at)`,
		WalletHash(address), address, ShortAddress(address), at)
	return err
}

// Owner is a signed-in wallet's row, or ErrNotFound.
func (d DB) Owner(ctx context.Context, walletHash string) (Owner, error) {
	var o Owner
	err := d.Pool.QueryRow(ctx, `select wallet_short, added_at, signed_at, passed_at, queued from mandate.owner_wallet where wallet_hash = $1`,
		walletHash).Scan(&o.Short, &o.AddedAt, &o.SignedAt, &o.PassedAt, &o.Queued)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, ErrNotFound
	}
	return o, err
}

// OwnersDue are the wallets whose owner signed in since signedSince and
// that were not passed since passedSince, the never passed first, then the
// longest waiting.
func (d DB) OwnersDue(ctx context.Context, signedSince, passedSince time.Time) ([]string, error) {
	rows, err := d.Pool.Query(ctx, `select address from mandate.owner_wallet where signed_at >= $1
		and (passed_at is null or passed_at < $2) order by passed_at nulls first, signed_at`, signedSince, passedSince)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// OwnersPassedSince is how many owner wallets were passed since t.
func (d DB) OwnersPassedSince(ctx context.Context, t time.Time) (int, error) {
	var n int
	err := d.Pool.QueryRow(ctx, `select count(*) from mandate.owner_wallet where passed_at >= $1`, t).Scan(&n)
	return n, err
}

// MarkOwnerPassed records a pass over a wallet and the notes it started.
func (d DB) MarkOwnerPassed(ctx context.Context, walletHash string, at time.Time, queued int) error {
	_, err := d.Pool.Exec(ctx, `update mandate.owner_wallet set passed_at = $2, queued = $3 where wallet_hash = $1`, walletHash, at, queued)
	return err
}

// ForgetOwners removes the wallets whose owner has not signed in since t.
func (d DB) ForgetOwners(ctx context.Context, t time.Time) (int, error) {
	tag, err := d.Pool.Exec(ctx, `delete from mandate.owner_wallet where signed_at < $1`, t)
	return int(tag.RowsAffected()), err
}

// SaveOwnerPass stores the latest owner pass.
func (d DB) SaveOwnerPass(ctx context.Context, p OwnerPass) error {
	_, err := d.Pool.Exec(ctx, `insert into mandate.owner_pass (one, at, kind, per_day, passed_today, every_secs) values (true, $1, $2, $3, $4, $5)
		on conflict (one) do update set at = excluded.at, kind = excluded.kind, per_day = excluded.per_day,
		passed_today = excluded.passed_today, every_secs = excluded.every_secs`,
		p.At, p.Kind, p.PerDay, p.PassedToday, int(p.Every/time.Second))
	return err
}

// LastOwnerPass is the latest owner pass, or ErrNotFound when none ran.
func (d DB) LastOwnerPass(ctx context.Context) (OwnerPass, error) {
	var p OwnerPass
	var secs int
	err := d.Pool.QueryRow(ctx, `select at, kind, per_day, passed_today, every_secs from mandate.owner_pass where one`).
		Scan(&p.At, &p.Kind, &p.PerDay, &p.PassedToday, &secs)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	p.Every = time.Duration(secs) * time.Second
	return p, err
}

// kindOf sorts canQueue's reason into a pass kind.
func kindOf(why string) string {
	switch {
	case strings.Contains(why, "refused"):
		return PassRefused
	case strings.Contains(why, "daily"):
		return PassDay
	}
	return PassOff
}

// PassOwners passes the wallets whose owner signed in within OwnerFor and
// that were not passed in the last 24 hours, at most OwnersPerDay a UTC
// day, and starts a note on each judged holding without one from the last
// 24 hours. Each wallet's stored read from the last 24 hours is reused. A
// wallet is marked passed before its notes start, so a failure is not
// retried until the next day. It returns how many notes it started.
func (s *Service) PassOwners(ctx context.Context) (int, error) {
	now := s.now()
	if n, err := s.DB.ForgetOwners(ctx, now.Add(-OwnerFor)); err != nil {
		return 0, err
	} else if n > 0 {
		s.sayOnce(fmt.Sprintf("%d signed-in wallets not visited for 7 days were removed", n))
	}
	if s.OwnersPerDay <= 0 {
		return 0, nil
	}
	day := now.Truncate(24 * time.Hour)
	passed, err := s.DB.OwnersPassedSince(ctx, day)
	if err != nil {
		return 0, err
	}
	state := OwnerPass{At: now, Kind: PassOK, PerDay: s.OwnersPerDay, PassedToday: passed, Every: OwnerEvery}
	defer func() {
		state.PassedToday = passed
		if state.Kind == PassOK && passed >= s.OwnersPerDay {
			state.Kind = PassFull
		}
		_ = s.DB.SaveOwnerPass(ctx, state)
	}()
	if ok, why := s.canQueue(ctx); !ok {
		state.Kind = kindOf(why)
		s.sayOnce(why)
		return 0, nil
	}
	due, err := s.DB.OwnersDue(ctx, now.Add(-OwnerFor), now.Add(-CacheFor))
	if err != nil {
		return 0, err
	}
	demo := map[string]bool{}
	if s.Wallets != nil {
		for _, w := range s.Wallets() {
			demo[w] = true
		}
	}
	var errs []error
	total := 0
	for _, w := range due {
		if demo[w] {
			continue // the demo wallet is passed as the demo wallet
		}
		if passed >= s.OwnersPerDay {
			state.Kind = PassFull
			s.sayOnce(fmt.Sprintf("%d signed-in wallets were passed today, the daily limit", s.OwnersPerDay))
			break
		}
		if ok, why := s.canQueue(ctx); !ok {
			state.Kind = kindOf(why)
			s.sayOnce(why)
			break
		}
		wh := WalletHash(w)
		if err := s.DB.MarkOwnerPassed(ctx, wh, now, 0); err != nil {
			return total, err
		}
		passed++
		queued, werrs := s.passWallet(ctx, w, false)
		errs = append(errs, werrs...)
		total += queued
		if err := s.DB.MarkOwnerPassed(ctx, wh, now, queued); err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

// passWallet reads one wallet (a read from the last 24 hours is reused
// unless fresh) and starts a note on each judged holding without one from
// the last 24 hours. It returns how many notes it started.
func (s *Service) passWallet(ctx context.Context, w string, fresh bool) (int, []error) {
	short := ShortAddress(w)
	hs, err := s.readWallet(ctx, w, fresh)
	if err != nil {
		return 0, []error{fmt.Errorf("wallet %s: %s", short, clients.RedactText(strings.ReplaceAll(err.Error(), w, short)))}
	}
	var errs []error
	queued := 0
	for _, h := range hs {
		if !h.Judged {
			continue
		}
		if ok, why := s.canQueue(ctx); !ok {
			s.sayOnce(why)
			break
		}
		id, err := s.Ask(ctx, Token{Mint: h.Mint, Symbol: h.Symbol}, WalletHash(w), short)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %s", h.Symbol, clients.RedactText(err.Error())))
			continue
		}
		if id > 0 {
			queued++
		}
	}
	s.sayOnce(fmt.Sprintf("wallet %s: %d holdings read, %d notes started", short, len(hs), queued))
	return queued, errs
}
