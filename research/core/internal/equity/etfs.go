package equity

import "strings"

// The ETF universe moved here from core/internal/themes (14 Oct 2026) so
// the daily portfolio review (core/internal/portfolio) can tell an ETF
// from a company without importing the themes; themes/universe.go keeps
// its names as aliases.

// The stock market's themes: a curated list
// of liquid US sector and thematic ETFs is the yardstick, as CoinGecko's
// categories are for coins. Each ETF is a possible theme; its holdings are
// the theme's members. The ETF itself is never a member and never a
// candidate (the stock safety check refuses ETFs and funds): it is only
// measured against the benchmark, SPY (and QQQ as well for the technology
// ETFs, so a Nasdaq rally alone is not a theme).
//
// Holdings come from the ETF's latest N-PORT-P filing on SEC EDGAR (free,
// filed monthly and made public quarterly, so up to about three months
// old), matched to tickers by company name (equity.ETFHoldings). When EDGAR
// cannot be read or matches too few names, the curated list below stands in;
// it is the largest US listed holdings as of October 2026 from the issuers'
// published fact sheets, and the theme page says which source was used.

// ETF is one yardstick.
type ETF struct {
	Ticker string
	Name   string
	// Tech: measured against QQQ as well as SPY.
	Tech bool
	// Holdings is the curated fallback: US listed tickers, largest first.
	Holdings []string
}

// Benchmarks for stock themes.
const (
	SPY = "SPY"
	QQQ = "QQQ"
)

// StockETFs is the curated universe: the 11 Select Sector SPDRs and 19
// industry and thematic ETFs with a daily dollar volume in the tens of
// millions or more.
var StockETFs = []ETF{
	{"XLK", "Technology", true, []string{"NVDA", "AAPL", "MSFT", "AVGO", "ORCL", "AMD", "PLTR", "CSCO", "IBM", "CRM", "MU", "INTU", "NOW", "ADBE", "QCOM"}},
	{"XLE", "Energy", false, []string{"XOM", "CVX", "COP", "WMB", "EOG", "KMI", "SLB", "PSX", "MPC", "OKE", "VLO", "BKR", "OXY", "HAL", "FANG"}},
	{"XLU", "Utilities", false, []string{"NEE", "SO", "DUK", "CEG", "VST", "AEP", "SRE", "D", "EXC", "XEL", "PCG", "PEG", "ETR", "ED", "NRG"}},
	{"XLF", "Financials", false, []string{"BRK-B", "JPM", "V", "MA", "BAC", "WFC", "GS", "MS", "AXP", "SCHW", "C", "BLK", "SPGI", "PGR", "COF"}},
	{"XLV", "Health care", false, []string{"LLY", "JNJ", "ABBV", "UNH", "MRK", "ABT", "TMO", "ISRG", "AMGN", "BSX", "GILD", "DHR", "PFE", "SYK", "VRTX"}},
	{"XLI", "Industrials", false, []string{"GE", "CAT", "RTX", "UBER", "GEV", "BA", "HON", "UNP", "ETN", "DE", "LMT", "ADP", "PH", "TT", "WM"}},
	{"XLB", "Materials", false, []string{"LIN", "SHW", "ECL", "APD", "NEM", "FCX", "CTVA", "NUE", "VMC", "MLM", "DD", "PPG", "IP", "DOW", "STLD"}},
	{"XLP", "Consumer staples", false, []string{"COST", "WMT", "PG", "KO", "PM", "PEP", "MDLZ", "MO", "CL", "KMB", "KDP", "KR", "GIS", "SYY", "HSY"}},
	{"XLY", "Consumer discretionary", false, []string{"AMZN", "TSLA", "HD", "MCD", "BKNG", "TJX", "LOW", "SBUX", "NKE", "ORLY", "CMG", "RCL", "MAR", "ABNB", "GM"}},
	{"XLC", "Communication services", true, []string{"META", "GOOGL", "NFLX", "TMUS", "DIS", "T", "VZ", "EA", "CMCSA", "TTWO", "CHTR", "WBD", "OMC", "LYV"}},
	{"XLRE", "Real estate", false, []string{"PLD", "AMT", "WELL", "EQIX", "SPG", "DLR", "O", "PSA", "CCI", "CBRE", "VICI", "CSGP", "EXR", "AVB", "IRM"}},
	{"SMH", "Semiconductors", true, []string{"NVDA", "TSM", "AVGO", "AMD", "ASML", "MU", "QCOM", "LRCX", "AMAT", "KLAC", "TXN", "INTC", "ADI", "MRVL", "SNPS"}},
	{"IGV", "Software", true, []string{"ORCL", "MSFT", "CRM", "PLTR", "NOW", "INTU", "ADBE", "PANW", "CRWD", "APP", "SNPS", "CDNS", "FTNT", "ADSK", "WDAY"}},
	{"CIBR", "Cybersecurity", true, []string{"AVGO", "CSCO", "CRWD", "PANW", "FTNT", "ZS", "NET", "OKTA", "CHKP", "CYBR", "GEN", "AKAM", "S", "QLYS"}},
	{"QTUM", "Quantum computing", true, []string{"IONQ", "RGTI", "QBTS", "QUBT", "IBM", "GOOGL", "HON", "NVDA", "AMD", "MU"}},
	{"URA", "Uranium and nuclear", false, []string{"CCJ", "OKLO", "NXE", "UEC", "LEU", "SMR", "UUUU", "DNN", "BWXT", "NNE"}},
	{"TAN", "Solar", false, []string{"FSLR", "ENPH", "NXT", "RUN", "SEDG", "ARRY", "CSIQ", "SHLS", "JKS", "HASI"}},
	{"GRID", "Grid infrastructure", false, []string{"ETN", "JCI", "PWR", "HUBB", "NVT", "GEV", "VRT", "ITRI", "AYI", "ESE"}},
	{"ITA", "Aerospace and defense", false, []string{"GE", "RTX", "BA", "LMT", "GD", "NOC", "TDG", "HWM", "AXON", "LHX", "TXT", "HII", "CW", "BWXT", "WWD"}},
	{"XBI", "Biotech", false, []string{"EXAS", "INSM", "ALNY", "NBIX", "SRPT", "IONS", "UTHR", "VRTX", "REGN", "GILD", "AMGN", "BMRN", "INCY", "NTRA", "ROIV"}},
	{"COPX", "Copper miners", false, []string{"FCX", "SCCO", "TECK", "HBM", "ERO", "BHP", "RIO", "TGB"}},
	{"GDX", "Gold miners", false, []string{"NEM", "AEM", "WPM", "FNV", "GFI", "KGC", "AU", "RGLD", "PAAS", "AGI", "HMY", "EQX"}},
	{"LIT", "Lithium and batteries", false, []string{"ALB", "SQM", "TSLA", "ENVX", "LAC", "SGML"}},
	{"XOP", "Oil and gas producers", false, []string{"EQT", "EXE", "AR", "RRC", "FANG", "DVN", "EOG", "COP", "OXY", "APA", "OVV", "CTRA", "MTDR", "PR", "CHRD"}},
	{"KRE", "Regional banks", false, []string{"CFG", "HBAN", "RF", "FITB", "MTB", "KEY", "ZION", "WAL", "EWBC", "FHN", "WBS", "SNV", "PNFP", "WTFC"}},
	{"XHB", "Homebuilders", false, []string{"DHI", "LEN", "PHM", "NVR", "TOL", "BLD", "HD", "LOW", "OC", "MAS", "TMHC", "KBH", "MTH", "BLDR", "CARR"}},
	{"JETS", "Airlines", false, []string{"DAL", "UAL", "AAL", "LUV", "ALK", "ULCC", "JBLU", "SKYW", "ALGT"}},
	{"PAVE", "Infrastructure", false, []string{"PWR", "ETN", "TT", "HWM", "PH", "URI", "VMC", "MLM", "NUE", "SRE", "FAST", "EMR", "CSX", "CRH", "STLD"}},
	{"KWEB", "China internet", false, []string{"BABA", "PDD", "JD", "TCOM", "BIDU", "NTES", "BEKE", "TME", "YMM", "VIPS"}},
	{"WGMI", "Bitcoin miners and AI hosting", false, []string{"IREN", "CIFR", "CLSK", "WULF", "MARA", "RIOT", "HUT", "BTDR", "CORZ", "APLD"}},
}

// ETFByTicker finds a curated ETF.
func ETFByTicker(t string) (ETF, bool) {
	t = strings.ToUpper(strings.TrimSpace(t))
	for _, e := range StockETFs {
		if e.Ticker == t {
			return e, true
		}
	}
	return ETF{}, false
}

// IsYardstick reports a ticker the themes use as a benchmark or yardstick:
// never a member.
func IsYardstick(t string) bool {
	t = strings.ToUpper(strings.TrimSpace(t))
	if t == SPY || t == QQQ {
		return true
	}
	_, ok := ETFByTicker(t)
	return ok
}
