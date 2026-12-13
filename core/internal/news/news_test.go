package news

import (
	"testing"
)

const rss = `<?xml version="1.0"?><rss><channel>
<item><title>Example Coin jumps 20% as volume doubles - The Daily</title><link>https://news.example/a</link>
<pubDate>Sat, 05 Dec 2026 10:00:00 GMT</pubDate><source url="https://daily.example">The Daily</source></item>
<item><title>Markets wrap: stocks flat</title><link>https://news.example/b</link><pubDate>Sat, 05 Dec 2026 09:00:00 GMT</pubDate></item>
</channel></rss>`

const atom = `<feed xmlns="http://www.w3.org/2005/Atom"><entry><title>Why $EXA holders are watching</title>
<link href="https://site.example/c"/><updated>2026-12-05T08:00:00Z</updated><summary>text</summary></entry></feed>`

func TestParseAndNames(t *testing.T) {
	c := Coin{Mint: "m", Symbol: "EXA", Name: "Example Coin"}
	es := Parse([]byte(rss))
	if len(es) != 2 || es[0].Link != "https://news.example/a" || es[0].Source != "The Daily" || when(es[0].Pub) == nil {
		t.Fatalf("rss: %+v", es)
	}
	if !names(c, es[0].Title) || names(c, es[1].Title) {
		t.Fatal("the coin's name was not matched as it should be")
	}
	as := Parse([]byte(atom))
	if len(as) != 1 || as[0].Link != "https://site.example/c" || when(as[0].Updated) == nil || !names(c, as[0].Title) {
		t.Fatalf("atom: %+v", as)
	}
	// a ticker inside another word, or in small letters, is not the coin
	if names(c, "An exam for hexagons") || names(Coin{Symbol: "UP"}, "Stocks are UP") {
		t.Fatal("a word was taken for the ticker")
	}
	if titleKey("Example Coin jumps 20%! - The Daily") != titleKey("example coin jumps 20") {
		t.Fatal("the same headline has two keys")
	}
}

// Headlines Mandate stored in December: pages that tell nothing about the
// coin are dropped, news is kept.
func TestNoiseAndEverydayNames(t *testing.T) {
	for _, h := range []string{
		"1 USELESS to ETH - Useless Coin to Ethereum Live Exchange Rate - Bleap",
		"1 NBT to SOL - NanoByte Token to Solana Live Exchange Rate",
		"AI XOVIA (AIX) - $0.1355 - Bleap",
		"MOO DENG (MOODENG) - $0.00000122",
		"YZY MONEY Price (YZY/USD) Today | Live Price, Market Cap & Chart",
		"Trade WEN/USDT Wen on MEXC Exchange",
		"Useless Coin Seasonality",
		"Ore USD (ORE32782-USD) Seasonal returns chart",
		`Pump Fun App Referral Code "FUN100" – Track Crypto Prices and Market…`,
		"Dogwifhat (WIF) Price Today | Quotes & News",
		"USELESS para USD",
		"Convert 0.01 WIF (dogwifhat) to QAR (Qatari Rial)",
	} {
		if !Noise(h) {
			t.Errorf("kept a page that tells nothing: %q", h)
		}
	}
	for _, h := range []string{
		"Injective Opens CypherOS Testnet, Letting INJ and USDC Move Without a Visible Trail",
		"Solana wallets linked to Kyle Samani move $53.1M in SOL as price rebounds",
		"Pump.fun moves $5.83M in SOL to Kraken",
		"Moonbirds: Supply Unlock Releases at Least 17.36 Million BIRB - Jan 2027",
		"Pyth Network (PYTH) Price Drops 6.7% Amid Market Fear",
		"Backpack Wins CFTC Approval for U.S. Derivatives Exchange as BP Jumps More Than 20%",
	} {
		if Noise(h) {
			t.Errorf("dropped news: %q", h)
		}
	}
	// a name that is only the ticker in other letters may be an everyday word
	cloud := Coin{Symbol: "CLOUD", Name: "Cloud"}
	if names(cloud, "Salesforce and Google Cloud launch GeminiForce") || !names(cloud, "CLOUD stakers vote on the new fee") {
		t.Error("Cloud was matched as a word, or CLOUD was missed")
	}
	cash := Coin{Symbol: "CASH", Name: "CASH"}
	if names(cash, "Tornado Cash loses $44 million after Ethereum warning") || names(cash, "Bitcoin Cash Tumbles 17%") {
		t.Error("Cash was matched as a word")
	}
	bonk, grass := Coin{Symbol: "BONK", Name: "Bonk"}, Coin{Symbol: "GRASS", Name: "Grass"}
	if !names(bonk, "Bonk falls as short-term momentum signals remain weak") || !names(grass, "Grass Token Surges Following Airdrop") || names(grass, "Grass prices rise in the Midwest") {
		t.Error("a coin named as a word was missed, or the word was taken for it")
	}
	pump := Coin{Symbol: "PUMP", Name: "Pump.fun"}
	if !names(pump, "Pump.fun moves $5.83M in SOL to Kraken") || names(pump, "ZachXBT accuses Shane Qiu of running a pump-and-dump") {
		t.Error("Pump.fun was missed, or a pump-and-dump was taken for it")
	}
}
