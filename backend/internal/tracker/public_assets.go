package tracker

import (
	"maps"
	"slices"
	"strings"
)

// publicAssets are the assets the public track record covers, so that it never
// shows what one member follows. They were the scanner's lists on 28 Dec 2026,
// copied so that changing the scanner can't rewrite the record. Never remove
// one: its misses would vanish from the page. Add one only before it has any
// scored forecasts, so results never decide what is shown.
var publicAssets = func() map[string]bool {
	set := map[string]bool{}
	for _, s := range strings.Fields(`
		AAPL MSFT NVDA AMZN GOOGL META TSLA BRK-B JPM V UNH XOM LLY AVGO JNJ WMT MA PG HD COST
		ORCL NFLX AMD CRM BAC KO PEP ADBE CSCO INTC DIS MCD CAT GS BA PLTR UBER SHOP
		SPY QQQ IWM DIA EFA EEM VGK EWJ FXI INDA EWZ EWU EWG TLT HYG GLD SLV USO XLE XLF XLK XLV SMH ARKK
		ASML TSM NVO SAP TM BABA SONY SHEL AZN HSBC UL BHP RIO MELI NU SE INFY HDB
		BTC-USD ETH-USD SOL-USD BNB-USD XRP-USD ADA-USD DOGE-USD AVAX-USD LINK-USD DOT-USD LTC-USD BCH-USD
		TRX-USD XLM-USD ATOM-USD NEAR-USD
		GC=F SI=F CL=F NG=F HG=F PL=F ZC=F ZW=F ZS=F KC=F`) {
		set[s] = true
	}
	return set
}()

// PublicAssets lists the assets of the public record, in order.
func PublicAssets() []string { return slices.Sorted(maps.Keys(publicAssets)) }

// IsPublic reports whether an asset is part of the public record.
func IsPublic(symbol string) bool { return publicAssets[symbol] }
