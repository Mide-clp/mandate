package labels

import (
	"reflect"
	"testing"
)

func TestDeriveRules(t *testing.T) {
	gh := map[string]string{"github": "https://github.com/example-labs"}
	for _, c := range []struct {
		name string
		in   Input
		want []string
	}{
		{"a stock is only a stock", Input{Kind: "stock", Name: "Doge Holdings", Description: "AI and gaming"}, []string{Stock}},
		{"a DefiLlama lending protocol", Input{Kind: "protocol", Category: "Lending", Name: "Lanternbank"}, []string{Protocol, DeFi}},
		{"a DefiLlama CDP issues a stablecoin", Input{Kind: "protocol", Category: "CDP"}, []string{Protocol, DeFi, Stablecoin}},
		{"a DefiLlama chain is a layer 1", Input{Kind: "protocol", Category: "Chain"}, []string{Protocol, Layer1}},
		{"a DefiLlama bridge is a project", Input{Kind: "protocol", Category: "Bridge"}, []string{Protocol, Project}},
		{"a DefiLlama RWA protocol", Input{Kind: "protocol", Category: "RWA"}, []string{Protocol, RWA}},
		{"an unknown DefiLlama category", Input{Kind: "protocol", Category: "Something New"}, []string{Protocol}},
		{"CoinGecko tags", Input{Kind: "coin", CGTags: []string{"layer-1", "smart-contract-platform", "artificial-intelligence"}}, []string{Layer1, AI}},
		{"CoinGecko meme tag", Input{Kind: "coin", CGTags: []string{"meme-token"}}, []string{Meme}},
		{"a pump.fun mint", Input{Kind: "token", Chain: "solana", Identifier: "Glim1111111111111111111111111111111111pump", Name: "Glimmer"}, []string{Meme}},
		{"a letsbonk mint", Input{Kind: "token", Chain: "solana", Identifier: "Quil1111111111111111111111111111111111bonk"}, []string{Meme}},
		{"pump suffix off Solana is not a mint rule", Input{Kind: "token", Chain: "base", Identifier: "0xabc0000000000000000000000000000000000pump"}, []string{}},
		{"meme word in the name", Input{Kind: "token", Name: "Moon Hamster", Symbol: "MHAM"}, []string{Meme}},
		{"meme root inside a word", Input{Kind: "token", Name: "Glowpup", Symbol: "GPUP"}, []string{Meme}},
		{"meme root in the symbol", Input{Kind: "token", Name: "Greenleaf", Symbol: "PEPE2"}, []string{Meme}},
		{"a meme word must be whole", Input{Kind: "token", Name: "Catalyst Network", Symbol: "CATN"}, []string{}},
		{"the profile's own words", Input{Kind: "token", Description: "An AI agent framework for on-chain trading."}, []string{AI}},
		{"a community meme token", Input{Kind: "token", Description: "The goodest pup. Community meme token."}, []string{Meme}},
		{"RWA and DeFi words", Input{Kind: "token", Description: "Tokenized treasuries with yield for everyone"}, []string{DeFi, RWA}},
		{"a rollup", Input{Kind: "token", Description: "A ZK rollup on Ethereum"}, []string{Layer2}},
		{"privacy", Input{Kind: "token", Description: "Private payments with zero-knowledge proofs"}, []string{Privacy}},
		{"gaming", Input{Kind: "token", Description: "A play-to-earn game"}, []string{Gaming}},
		{"a stablecoin symbol", Input{Kind: "coin", Symbol: "USDC"}, []string{Stablecoin}},
		{"code in the open makes a project", Input{Kind: "token", Name: "Quillmint", Links: gh}, []string{Project}},
		{"a memecoin with code is still a memecoin", Input{Kind: "token", Name: "Doge Tools", Links: gh}, []string{Meme}},
		{"a protocol with code stays a protocol", Input{Kind: "protocol", Category: "Dexs", Links: gh}, []string{Protocol, DeFi}},
		{"nothing to go on", Input{Kind: "token", Name: "Tidewell"}, []string{}},
	} {
		got := Derive(c.in)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestNormaliseAndMerge(t *testing.T) {
	if got := Normalise([]string{"ai", "Meme", "nonsense", "MEME", " layer 1 "}); !reflect.DeepEqual(got, []string{Meme, Layer1, AI}) {
		t.Fatalf("normalise: %v", got)
	}
	if got := Normalise(nil); got == nil || len(got) != 0 {
		t.Fatalf("never nil: %v", got)
	}
	if got := Merge([]string{Meme}, []string{"Project", "AI"}); !reflect.DeepEqual(got, []string{Project, AI}) {
		t.Fatalf("the Scout's labels replace the rules': %v", got)
	}
	if got := Merge([]string{Meme}, []string{"not a label"}); !reflect.DeepEqual(got, []string{Meme}) {
		t.Fatalf("no usable Scout labels keep the rules': %v", got)
	}
}

func TestEveryCategoryMapsToALabel(t *testing.T) {
	for cat, l := range CGCategory {
		if len(Normalise([]string{l})) != 1 {
			t.Errorf("%s maps to %q, not a label", cat, l)
		}
	}
	for cat, ls := range llamaCategory {
		if len(Normalise(ls)) != len(ls) {
			t.Errorf("%s maps to %v, not all labels", cat, ls)
		}
	}
	if len(All) != 13 || len(Help) != len(All) {
		t.Fatalf("thirteen labels, each with help: %d, %d", len(All), len(Help))
	}
}
