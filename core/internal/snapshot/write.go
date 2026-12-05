package snapshot

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// The repo's scan (scripts/check-scan.sh), as the export applies it before
// writing: no key-shaped value, no key value of this copy, and no
// address-shaped string that is not pinned, a coin's mint in the snapshot,
// a fingerprint's signature in it, or a run of a hex hash.
var (
	addrRe = regexp.MustCompile(`[1-9A-HJ-NP-Za-km-z]{32,88}`)
	hexRe  = regexp.MustCompile(`^[1-9a-f]+$`)
	keyRes = []*regexp.Regexp{
		regexp.MustCompile(`CG-[A-Za-z0-9]{20,}`),
		regexp.MustCompile(`AIza[0-9A-Za-z_-]{35}`),
		regexp.MustCompile(`sk-(proj-)?[A-Za-z0-9]{20,}`),
		regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`),
		regexp.MustCompile(`[?&](api-key|api_key|apikey)=[A-Za-z0-9-]{16,}`),
		regexp.MustCompile(`\[ *([0-9]{1,3} *, *){63}[0-9]{1,3} *\]`),
	}
)

// Pin section markers in scripts/address-pins.txt: the export rewrites the
// lines between them, so a later export drops pins it no longer needs.
const (
	pinsBegin = "# Snapshot pins begin (mandate snapshot export): coin mints, the fingerprints' signatures on Solana and runs of hex hashes in core/internal/snapshot/data. No wallet."
	pinsEnd   = "# Snapshot pins end"
)

// Options say where the repo's scan lives and what must never be written.
type Options struct {
	// Pins is scripts/address-pins.txt; "" checks against Secrets and the
	// snapshot's own mints and signatures only, and pins nothing.
	Pins string
	// Scan is scripts/check-scan.sh, run over the written files before they
	// replace dir; "" skips it.
	Scan string
	// ScanEnv is added to the scan's environment (MANDATE_KEYS_DIR).
	ScanEnv []string
	// Secrets are values that must never appear (this copy's keys, its RPC
	// URL, its demo wallet).
	Secrets []string
}

// Report is what Write did.
type Report struct {
	Files    int
	Bytes    int64
	Redacted int // addresses replaced in answers
	Pinned   int // lines in the pins section
}

// Problem is one thing the scan found: the file, and what kind of value
// (never the value).
type Problem struct {
	File string
	What string
}

// ErrScan is returned when the scan finds something; nothing was written.
type ErrScan struct{ Problems []Problem }

func (e *ErrScan) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "the scan found %d thing(s) that may not be published; nothing was written:", len(e.Problems))
	for _, p := range e.Problems {
		fmt.Fprintf(&b, "\n  %s: %s", p.File, p.What)
	}
	return b.String()
}

// Render turns a snapshot into its files (relative path to bytes), after
// replacing every address in an answer that is not allowed by redacted-N.
// It changes s (answer bodies, sizes and redaction counts).
func Render(s *Snapshot, pinned map[string]bool) (map[string][]byte, int, error) {
	if err := s.Wallet.check(); err != nil {
		return nil, 0, err
	}
	allowed := s.allowed()
	keep := func(a string) bool { return pinned[a] || allowed[a] || hexRe.MatchString(a) }
	files := map[string][]byte{}
	names := map[string]string{}
	total := 0
	for i := range s.Answers {
		a := &s.Answers[i]
		if a.Body == nil {
			a.Pruned, a.Bytes, a.Redacted = true, 0, 0
			continue
		}
		valid := json.Valid(a.Body)
		n := 0
		body := addrRe.ReplaceAllFunc(a.Body, func(b []byte) []byte {
			x := string(b)
			if keep(x) {
				return b
			}
			n++
			p, ok := names[x]
			if !ok {
				p = fmt.Sprintf("redacted-%d", len(names)+1)
				names[x] = p
			}
			return []byte(p)
		})
		if valid && !json.Valid(body) {
			return nil, 0, fmt.Errorf("answer %s is no longer JSON after its addresses were replaced", a.Hash)
		}
		a.Body, a.Bytes, a.Redacted = body, len(body), n
		total += n
		files[answerPath(a.Hash)] = append(append([]byte(nil), body...), '\n')
	}
	s.count()
	bodies := make([][]byte, len(s.Answers))
	for i := range s.Answers {
		bodies[i], s.Answers[i].Body = s.Answers[i].Body, nil
	}
	b, err := json.MarshalIndent(s, "", "  ")
	for i := range s.Answers {
		s.Answers[i].Body = bodies[i]
	}
	if err != nil {
		return nil, 0, err
	}
	files["snapshot.json"] = append(b, '\n')
	return files, total, nil
}

var hashName = regexp.MustCompile(`^[0-9a-f]{64}$`)

func answerPath(hash string) string { return "answers/" + hash + ".json" }

// allowed are the address-shaped strings a snapshot keeps on purpose: its
// coins' mints (also lower-cased, as CoinGecko keys some answers) and its
// fingerprints' signatures.
func (s *Snapshot) allowed() map[string]bool {
	out := map[string]bool{}
	for _, set := range []map[string]bool{strs(s.Tables.WatchsetCoin, "mint"), strs(s.Tables.Notes, "mint"), strs(s.Tables.Facts, "mint")} {
		for k := range set {
			out[k], out[strings.ToLower(k)] = true, true
		}
	}
	for k := range strs(s.Tables.Notes, "fingerprint_signature") {
		out[k] = true
	}
	if s.Wallet != nil {
		for _, h := range s.Wallet.Holdings {
			out[h.Mint], out[strings.ToLower(h.Mint)] = true, true
		}
	}
	return out
}

// shortForm is a wallet's short form (notes.ShortAddress): 4 letters, an
// ellipsis and 4 letters.
var shortForm = regexp.MustCompile(`^[1-9A-HJ-NP-Za-km-z]{4}…[1-9A-HJ-NP-Za-km-z]{4}$`)

// check refuses a sample wallet that could hold more than its short form.
func (w *SampleWallet) check() error {
	if w == nil {
		return nil
	}
	if !shortForm.MatchString(w.Short) {
		return errors.New("the sample wallet carries only its short form, like 7Dxp…hTZK")
	}
	if w.ReadAt.IsZero() {
		return errors.New("the sample wallet has no read time")
	}
	for _, h := range w.Holdings {
		if !addrRe.MatchString(h.Mint) || h.Symbol == "" {
			return fmt.Errorf("the sample wallet's holding %d has no coin", h.Rank)
		}
	}
	return nil
}

// Scan applies the repo's scan to files: the problems, and the
// address-shaped strings that are kept on purpose and not pinned yet.
func Scan(s *Snapshot, files map[string][]byte, pinned map[string]bool, secrets []string) ([]Problem, []string) {
	allowed := s.allowed()
	var probs []Problem
	pin := map[string]bool{}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		b := files[n]
		for _, re := range keyRes {
			if re.Match(b) {
				probs = append(probs, Problem{n, "a key-shaped value"})
			}
		}
		for _, v := range secrets {
			if v = strings.TrimSpace(v); len(v) >= 12 && bytes.Contains(b, []byte(v)) {
				probs = append(probs, Problem{n, "a value of this copy's keys, its RPC URL or its wallet"})
			}
		}
		bad := 0
		for _, m := range addrRe.FindAll(b, -1) {
			a := string(m)
			switch {
			case pinned[a]:
			case allowed[a] || hexRe.MatchString(a):
				pin[a] = true
			default:
				bad++
			}
		}
		if bad > 0 {
			probs = append(probs, Problem{n, fmt.Sprintf("%d address-shaped string(s) that are not a coin's mint, a fingerprint or pinned in scripts/address-pins.txt", bad)})
		}
	}
	out := make([]string, 0, len(pin))
	for a := range pin {
		out = append(out, a)
	}
	sort.Strings(out)
	return probs, out
}

// readPins reads the pins file: the pins outside the snapshot's section,
// and the file's text without that section.
func readPins(path string) (map[string]bool, string, error) {
	pinned := map[string]bool{}
	if path == "" {
		return pinned, "", nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	var kept []string
	in := false
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		switch {
		case l == pinsBegin:
			in = true
			continue
		case l == pinsEnd:
			in = false
			continue
		case in:
			continue
		}
		kept = append(kept, l)
		if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, "#") {
			pinned[t] = true
		}
	}
	return pinned, strings.Join(kept, "\n") + "\n", nil
}

// Write renders s, scans it and, when nothing is found, writes it to dir
// (replacing what was there) and rewrites the snapshot's pins. With
// o.Scan set, the repo's scan runs over the new files first; when it fails
// the pins file is put back and nothing is written.
func Write(s *Snapshot, dir string, o Options) (Report, error) {
	var rep Report
	pinned, rest, err := readPins(o.Pins)
	if err != nil {
		return rep, err
	}
	files, redacted, err := Render(s, pinned)
	if err != nil {
		return rep, err
	}
	rep.Redacted = redacted
	probs, pins := Scan(s, files, pinned, o.Secrets)
	if len(probs) > 0 {
		return rep, &ErrScan{Problems: probs}
	}
	dir = filepath.Clean(dir)
	stage := dir + ".new"
	if err := os.RemoveAll(stage); err != nil {
		return rep, err
	}
	defer os.RemoveAll(stage)
	for name, b := range files {
		p := filepath.Join(stage, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return rep, err
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			return rep, err
		}
		rep.Files++
		rep.Bytes += int64(len(b))
	}
	var before []byte
	if o.Pins != "" {
		if before, err = os.ReadFile(o.Pins); err != nil {
			return rep, err
		}
		text := rest
		if len(pins) > 0 {
			text += pinsBegin + "\n" + strings.Join(pins, "\n") + "\n" + pinsEnd + "\n"
		}
		if err := os.WriteFile(o.Pins, []byte(text), 0o644); err != nil {
			return rep, err
		}
		rep.Pinned = len(pins)
	}
	// the new files take dir's place for the repo's scan; the old ones wait
	// outside it and come back if the scan refuses
	old := ""
	if _, err := os.Stat(dir); err == nil {
		if old, err = os.MkdirTemp("", "snapshot-old-*"); err != nil {
			return rep, err
		}
		defer os.RemoveAll(old)
		old = filepath.Join(old, "data")
		if err := moveDir(dir, old); err != nil {
			return rep, err
		}
	}
	undo := func() {
		_ = os.RemoveAll(dir)
		if old != "" {
			_ = moveDir(old, dir)
		}
		if o.Pins != "" {
			_ = os.WriteFile(o.Pins, before, 0o644)
		}
	}
	if err := moveDir(stage, dir); err != nil {
		undo()
		return rep, err
	}
	if o.Scan != "" {
		cmd := exec.Command(o.Scan)
		cmd.Dir = filepath.Dir(filepath.Dir(o.Scan))
		cmd.Env = append(os.Environ(), o.ScanEnv...)
		if out, err := cmd.CombinedOutput(); err != nil {
			undo()
			return rep, fmt.Errorf("the repo's scan refused the snapshot; nothing was written:\n%s", strings.TrimSpace(string(out)))
		}
	}
	return rep, nil
}

// moveDir renames a directory, copying it when a rename cannot cross
// file systems.
func moveDir(from, to string) error {
	if err := os.Rename(from, to); err == nil {
		return nil
	}
	err := filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		t := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(t, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(t, b, 0o644)
	})
	if err != nil {
		return err
	}
	return os.RemoveAll(from)
}
