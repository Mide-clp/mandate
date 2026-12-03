package chainread

import "context"

// Switch reads from Replay while UseReplay says so and from Live otherwise,
// deciding at every read, so the app goes live when a key appears with no
// restart.
type Switch struct {
	Replay, Live Reader
	UseReplay    func() bool
}

func (s *Switch) pick() Reader {
	if s.UseReplay != nil && s.UseReplay() {
		return s.Replay
	}
	return s.Live
}

func (s *Switch) Treasury(ctx context.Context, multisig string, vaultIndex uint8, agent string) (*Treasury, error) {
	return s.pick().Treasury(ctx, multisig, vaultIndex, agent)
}

func (s *Switch) Balances(ctx context.Context, owner string) (*Balances, error) {
	return s.pick().Balances(ctx, owner)
}

func (s *Switch) Mint(ctx context.Context, mint string) (*Mint, error) {
	return s.pick().Mint(ctx, mint)
}

func (s *Switch) Recorded() bool { return s.pick().Recorded() }
