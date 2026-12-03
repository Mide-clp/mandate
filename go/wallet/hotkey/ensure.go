package hotkey

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mide-clp/longtail-platform/go/datadir"
)

// Ensure loads the keypair at path, creating it on first start: a new key
// written as the 64-byte JSON array solana-keygen uses, mode 600. Creating
// it logs one line with the file name and the public address to fund; the
// secret is never logged or returned in any printable form. A file that
// exists but is empty is never overwritten: Ensure returns
// datadir.ErrEmptyKeyFile and the app runs without the key until it is
// filled in.
func Ensure(path string, log *slog.Logger) (*Signer, bool, error) {
	if log == nil {
		log = slog.Default()
	}
	b, err := os.ReadFile(path)
	switch {
	case err == nil:
		empty := strings.TrimSpace(string(b)) == ""
		zero(b)
		if empty {
			return nil, false, datadir.ErrEmptyKeyFile
		}
		s, err := Load(path)
		return s, false, err
	case !errors.Is(err, fs.ErrNotExist):
		return nil, false, fmt.Errorf("wallet key file: %w", err)
	}
	sg, err := NewEphemeral()
	if err != nil {
		return nil, false, err
	}
	var sb strings.Builder
	sb.WriteByte('[')
	for i, v := range sg.priv {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(strconv.Itoa(int(v)))
	}
	sb.WriteString("]\n")
	out := []byte(sb.String())
	sb.Reset()
	err = datadir.CreateExclusive(path, out)
	zero(out)
	if err != nil {
		if errors.Is(err, fs.ErrExist) { // another process made it first
			return Ensure(path, log)
		}
		return nil, false, fmt.Errorf("wallet key file %s: %w", filepath.Base(path), err)
	}
	log.Info("created a new wallet key on first start; fund this address to use it",
		"file", filepath.Base(path), "address", sg.PublicKey().String())
	return sg, true, nil
}
