package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/mandate/internal/messages"
)

// MessageRow is one in-app message (F31).
type MessageRow struct {
	ID       int64      `json:"id"`
	Kind     string     `json:"kind"`
	Ref      string     `json:"ref"`
	Sentence string     `json:"sentence"`
	Link     string     `json:"link"`
	ReadAt   *time.Time `json:"read_at"`
	At       time.Time  `json:"at"`
}

// MessageEvent is the stream event kind a new message is announced with.
const MessageEvent = "message_sent"

// FireMessage applies the fire-once rule (messages.Decide) to one change of
// state: the state is recorded in message_state, and a message row is
// written, with a message_sent stream event, only when Decide lets it
// through. kind is one of messages.ClauseState, ProposalState or
// Investigation; ref is what it is about ("line:runway", "proposal:12",
// "run:27"); sentence is the Activity sentence. It reports whether a message
// was written. Safe to call on every observation: a state that lasts writes
// nothing after the first time.
func (s *Store) FireMessage(ctx context.Context, teamID int64, kind messages.Kind, ref, state, sentence string, now time.Time) (bool, error) {
	rule, ok := messages.Rules[kind]
	if !ok {
		return false, fmt.Errorf("store: unknown message kind %q", kind)
	}
	key := messages.StateKey(kind, ref)
	fired := false
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		// The row exists before it is locked, so two callers for the same key
		// take turns instead of both seeing no state.
		if _, err := tx.Exec(ctx, `insert into mandate.message_state (team_id, key, state) values ($1, $2, '') on conflict do nothing`, teamID, key); err != nil {
			return err
		}
		var prev messages.State
		if err := tx.QueryRow(ctx, `select state, fired_at from mandate.message_state where team_id = $1 and key = $2 for update`, teamID, key).
			Scan(&prev.LastState, &prev.LastFiredAt); err != nil {
			return err
		}
		f := messages.Decide(rule, messages.Observation{Kind: kind, Ref: ref, State: state, Text: sentence}, &prev, now)
		next := messages.Apply(&prev, f, now)
		if _, err := tx.Exec(ctx, `update mandate.message_state set state = $3, fired_at = $4 where team_id = $1 and key = $2`,
			teamID, key, next.LastState, next.LastFiredAt); err != nil {
			return err
		}
		m, ok := messages.MessageOf(f)
		if !ok || m.Sentence == "" {
			return nil
		}
		if err := insertMessage(ctx, tx, teamID, string(m.Kind), m.Ref, m.Sentence, m.Link, now); err != nil {
			return err
		}
		fired = true
		return nil
	})
	return fired, err
}

type execer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// insertMessage writes a message row and announces it on the team's stream.
func insertMessage(ctx context.Context, q execer, teamID int64, kind, ref, sentence, link string, at time.Time) error {
	var id int64
	if err := q.QueryRow(ctx, `insert into mandate.message (team_id, kind, ref, sentence, link, at) values ($1, $2, $3, $4, $5, $6) returning id`,
		teamID, kind, ref, sentence, link, at).Scan(&id); err != nil {
		return err
	}
	var ev int64
	return q.QueryRow(ctx, `insert into mandate.event (team_id, kind, ref, sentence) values ($1, $2, $3, $4) returning id`,
		teamID, MessageEvent, fmt.Sprintf("message:%d", id), sentence).Scan(&ev)
}

// Messages lists a team's messages, newest first, and how many are unread.
func (s *Store) Messages(ctx context.Context, teamID int64, limit int) ([]MessageRow, int, error) {
	rows, err := s.Pool.Query(ctx, `select id, kind, ref, sentence, link, read_at, at from mandate.message
		where team_id = $1 order by at desc, id desc limit $2`, teamID, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []MessageRow{}
	for rows.Next() {
		var m MessageRow
		if err := rows.Scan(&m.ID, &m.Kind, &m.Ref, &m.Sentence, &m.Link, &m.ReadAt, &m.At); err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var unread int
	err = s.Pool.QueryRow(ctx, `select count(*) from mandate.message where team_id = $1 and read_at is null`, teamID).Scan(&unread)
	return out, unread, err
}

// MarkMessagesRead marks the team's messages read: the ids given, or every
// unread one when ids is empty. It returns how many changed.
func (s *Store) MarkMessagesRead(ctx context.Context, teamID int64, ids []int64, at time.Time) (int, error) {
	q := `update mandate.message set read_at = $2 where team_id = $1 and read_at is null`
	args := []any{teamID, at}
	if len(ids) > 0 {
		q += ` and id = any($3)`
		args = append(args, ids)
	}
	tag, err := s.Pool.Exec(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}
