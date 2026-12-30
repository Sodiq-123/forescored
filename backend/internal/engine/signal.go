package engine

// signalText is how each signal code reads to people. The codes themselves are
// stored in forecasts and matched by code, so only the display is worded as a
// forecast. LEAN UP and LEAN DOWN rest on weak evidence and must say so,
// because "Leans up" is reserved for a tested signal. Only method 1 made them.
// frontend/src/format.ts keeps the same words.
var signalText = map[string]string{
	"STRONG BUY":  "Leans strongly up",
	"BUY":         "Leans up",
	"STRONG SELL": "Leans strongly down",
	"SELL":        "Leans down",
	"LEAN UP":     "Weak lean up",
	"LEAN DOWN":   "Weak lean down",
	"HOLD":        "No clear lean",
	"NO EDGE":     "No proven edge",
}

// SignalText words a signal code for display; anything else is returned as is.
func SignalText(code string) string {
	if t, ok := signalText[code]; ok {
		return t
	}
	return code
}
