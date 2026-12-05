package fingerprint

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/wallet"
)

// lockKey is the advisory lock one pass holds, so two services on one
// database never send for the same note at once.
const lockKey = 0x6d616e6466 // "mandf"

// Loop fingerprints every written note.
type Loop struct {
	Pool *pgxpool.Pool
	// On is MANDATE_FINGERPRINT=on, read at each pass.
	On func() bool
	// Sender loads the agent's key and the RPC, at each pass; nil with no
	// key. cluster is what the RPC's genesis says.
	Sender func(ctx context.Context) (s *Sender, cluster string, err error)
	// Cluster is the cluster memos may go to (mainnet-beta in the app,
	// localnet in the validator test). Any other is refused.
	Cluster string
	// MaxPerPass bounds the memos one pass sends.
	MaxPerPass int
	said       string
}

func (l *Loop) say(msg string) {
	if msg != l.said {
		log.Printf("fingerprint: %s", msg)
		l.said = msg
	}
}

type pending struct {
	id        int64
	sha       string
	state     string
	sig       *string
	lastValid *int64
}

// Pass settles memos in flight and sends the next notes' memos.
func (l *Loop) Pass(ctx context.Context) error {
	if l.On == nil || !l.On() {
		l.say("off (MANDATE_FINGERPRINT is not on); notes wait without a fingerprint")
		return nil
	}
	conn, err := l.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	var got bool
	if err := conn.QueryRow(ctx, `select pg_try_advisory_lock($1)`, lockKey).Scan(&got); err != nil {
		return err
	}
	if !got {
		return nil // another service holds the pass
	}
	defer func() { _, _ = conn.Exec(context.Background(), `select pg_advisory_unlock($1)`, lockKey) }()

	rows, err := l.Pool.Query(ctx, `select id, sha256, fingerprint_state, fingerprint_signature, fingerprint_last_valid
		from mandate.analyst_note where status = 'ready' and not snapshot and sha256 is not null and fingerprint_state in ('', 'sending')
		order by written_at limit 50`)
	if err != nil {
		return err
	}
	ps, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (pending, error) {
		var p pending
		err := r.Scan(&p.id, &p.sha, &p.state, &p.sig, &p.lastValid)
		return p, err
	})
	if err != nil || len(ps) == 0 {
		return err
	}
	s, cluster, err := l.Sender(ctx)
	if err != nil {
		l.say("the agent's key or the RPC could not be loaded: " + clients.RedactText(err.Error()))
		return nil
	}
	if s == nil {
		l.say("no agent key; notes wait without a fingerprint")
		return nil
	}
	if cluster != l.Cluster {
		l.say(fmt.Sprintf("refused: the RPC serves %s, memos go only to %s", cluster, l.Cluster))
		return nil
	}
	sent := 0
	for _, p := range ps {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if p.state == "sending" {
			l.settle(ctx, s, p)
			continue
		}
		if l.MaxPerPass > 0 && sent >= l.MaxPerPass {
			continue
		}
		bal, err := s.RPC.GetBalance(ctx, s.Signer.PublicKey())
		if err != nil {
			l.say("the agent's balance could not be read: " + clients.RedactText(err.Error()))
			return nil
		}
		if bal < MinLamports {
			l.say(fmt.Sprintf("refused to send: the agent's key %s holds %.6f SOL, under 0.005 SOL; %d notes wait",
				short(s.Signer.PublicKey().String()), float64(bal)/wallet.LamportsPerSOL, len(ps)))
			return nil
		}
		if err := l.send(ctx, s, p); err != nil {
			log.Printf("fingerprint: note %d: %s", p.id, clients.RedactText(err.Error()))
		}
		sent++
	}
	return nil
}

func short(a string) string {
	if len(a) <= 8 {
		return a
	}
	return a[:4] + "…" + a[len(a)-4:]
}

// send sends one note's memo. The signature is stored (state sending)
// before the first send; the update only takes a note with no memo in
// flight, so a second sender stops there.
func (l *Loop) send(ctx context.Context, s *Sender, p pending) error {
	memo, err := MemoFor(p.sha)
	if err != nil {
		_, _ = l.Pool.Exec(ctx, `update mandate.analyst_note set fingerprint_state = 'refused', fingerprint_error = $2 where id = $1`, p.id, err.Error())
		return err
	}
	sctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	landed, err := s.Send(sctx, memo, func(sig string, lastValid uint64) error {
		tag, err := l.Pool.Exec(ctx, `update mandate.analyst_note set fingerprint_state = 'sending', fingerprint_memo = $2,
			fingerprint_signature = $3, fingerprint_last_valid = $4
			where id = $1 and fingerprint_state = '' and not snapshot`, p.id, memo, sig, int64(lastValid))
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errors.New("another sender took this note")
		}
		return nil
	})
	var ref *Refusal
	switch {
	case errors.As(err, &ref):
		_, _ = l.Pool.Exec(ctx, `update mandate.analyst_note set fingerprint_state = 'refused', fingerprint_error = $2 where id = $1`, p.id, ref.Error())
		return err
	case err != nil:
		// recorded as sending: the next pass settles it from Solana
		return err
	}
	return l.landed(ctx, p.id, landed)
}

func (l *Loop) landed(ctx context.Context, id int64, ld *Landed) error {
	at := time.Now().UTC()
	if ld.BlockTime != nil {
		at = ld.BlockTime.UTC()
	}
	_, err := l.Pool.Exec(ctx, `update mandate.analyst_note set fingerprint_state = 'landed', fingerprint_slot = $2, fingerprinted_at = $3,
		fingerprint_error = '' where id = $1 and fingerprint_signature = $4`, id, int64(ld.Slot), at, ld.Signature)
	if err == nil {
		log.Printf("fingerprint: note %d is on Solana in slot %d (%s)", id, ld.Slot, ld.Signature)
	}
	return err
}

// settle brings a memo in flight up to date from Solana: landed, still in
// flight, or never landed (then the note may be sent again).
func (l *Loop) settle(ctx context.Context, s *Sender, p pending) {
	if p.sig == nil {
		return
	}
	var lv uint64
	if p.lastValid != nil {
		lv = uint64(*p.lastValid)
	}
	o, ld, err := Recheck(ctx, s.RPC, *p.sig, lv)
	if err != nil {
		log.Printf("fingerprint: note %d: %s", p.id, clients.RedactText(err.Error()))
		return
	}
	switch o {
	case OnChain:
		_ = l.landed(ctx, p.id, ld)
	case Dropped, FailedOnChain:
		// Never a retry loop: a note is sent again once at most. The first
		// miss leaves a reason in fingerprint_error; a second miss refuses
		// the note, and a person decides.
		why := "its memo never landed"
		if o == FailedOnChain {
			why = "its memo landed with an error"
		}
		log.Printf("fingerprint: note %d: %s", p.id, why)
		_, _ = l.Pool.Exec(ctx, `update mandate.analyst_note set
				fingerprint_state = case when fingerprint_error = '' then '' else 'refused' end,
				fingerprint_error = case when fingerprint_error = '' then $3 || '; it will be sent once more'
					else fingerprint_error || '; ' || $3 || ' again, so it is not sent again' end
			where id = $1 and fingerprint_signature = $2 and fingerprint_state = 'sending'`, p.id, *p.sig, why)
	}
}
