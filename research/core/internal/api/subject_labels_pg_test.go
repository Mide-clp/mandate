package api

import (
	"context"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The asset page's header chips are Mandate's own labels: GET
// /api/subjects/{id} returns subjects.labels in the taxonomy's words and
// order, and the finding's labels are normalised the same way, so a
// source's raw category ("Decentralized Finance (DeFi)", "defi") never
// reaches the header. Fictional assets only.
func TestSubjectDetailCarriesTheMandateLabels(t *testing.T) {
	pool := testPool(t)
	s := New(pool, watchToken, t.TempDir())
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	ctx := context.Background()
	tag := fmt.Sprintf("%d%04d", time.Now().UnixNano()%1e9, rand.Intn(10000))
	one := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	coin := one(`insert into subjects (kind, identifier, name, status, labels) values ('coin', $1, $2, 'scouted',
		'{RWA,defi,"Decentralized Finance (DeFi)",DeFi}') returning id::text`, "ledger-lend-"+tag, "Ledger Lend "+tag)
	one(`insert into candidates (identifier, name, feed, feeds, kind, symbol, first_seen, last_seen, seen_count, subject_id, status, labels)
		values ($1, $2, 'coingecko', '{coingecko}', 'coin', 'LDGR', now(), now(), 1, $3, 'scouted', '{yield,DeFi,lending}') returning id::text`,
		"ledger-lend-"+tag, "Ledger Lend "+tag, coin)
	stock := one(`insert into subjects (kind, identifier, name, status, labels) values ('stock', $1, $2, 'watchlist', '{Stock}') returning id::text`,
		"FKST"+tag[:4], "Fakestone Tools "+tag)
	bare := one(`insert into subjects (kind, identifier, name, status) values ('coin', $1, $2, 'candidate') returning id::text`,
		"bare-coin-"+tag, "Bare Coin "+tag)

	labelsOf := func(id string) []string {
		t.Helper()
		var out struct {
			Subject struct {
				Labels []string `json:"labels"`
			} `json:"subject"`
		}
		if code := getJSONAs(t, srv, "/api/subjects/"+id, &out); code != http.StatusOK {
			t.Fatalf("subject %s: %d", id, code)
		}
		if out.Subject.Labels == nil {
			t.Fatalf("subject %s: labels is null, want a list", id)
		}
		return out.Subject.Labels
	}
	if got := strings.Join(labelsOf(coin), ","); got != "DeFi,RWA" {
		t.Fatalf("coin labels %q, want DeFi,RWA (raw categories dropped, taxonomy order)", got)
	}
	if got := strings.Join(labelsOf(stock), ","); got != "Stock" {
		t.Fatalf("stock labels %q", got)
	}
	if got := labelsOf(bare); len(got) != 0 {
		t.Fatalf("unlabelled coin labels %v, want none", got)
	}

	var fd struct {
		Candidate *struct {
			Labels []string `json:"labels"`
		} `json:"candidate"`
	}
	if code := getJSONAs(t, srv, "/api/subjects/"+coin+"/finding", &fd); code != http.StatusOK || fd.Candidate == nil {
		t.Fatalf("finding: %d %+v", code, fd)
	}
	if got := strings.Join(fd.Candidate.Labels, ","); got != "DeFi" {
		t.Fatalf("finding labels %q, want DeFi", got)
	}
}
