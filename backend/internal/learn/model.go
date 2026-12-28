package learn

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"time"
	"unicode"
	"unicode/utf8"
)

// The personal model learns from one person's own trades (paper trades and
// practice buys) which of their setups tend to lose. With tens of trades,
// anything bigger than a single yes-or-no question would fit noise, so it
// asks each question in Conds and keeps the one that splits winners from
// losers most. The chance of luck accounts for having picked the best of
// many questions: the same search is rerun on shuffled results.
const (
	MinSide   = 3    // trades on each side of a question before it's compared
	ClearLuck = 0.25 // an early read names a hint below this chance of luck
	PassLuck  = 0.05 // the full test needs less than this
	shuffles  = 2000
)

// Sample is one trade as the model sees it. Practice rounds are picked so that
// rising and falling months come up equally often, so each counts by how
// common its kind of month really is. Otherwise practice would pull every win
// rate towards a coin toss, and look like a setup that wins more or less.
type Sample struct {
	At       time.Time
	Practice bool
	Weight   float64 // 0 means 1, as for every paper trade
	Win      bool    // made money after fees
	Answers  map[string]bool
}

// result is how a trade turned out and how much it counts.
type result struct {
	win    bool
	weight float64
}

func results(ss []Sample) []result {
	out := make([]result, len(ss))
	for i, s := range ss {
		out[i] = result{s.Win, s.Weight}
		if s.Weight <= 0 {
			out[i].weight = 1
		}
	}
	return out
}

// side is the trades that gave one answer to a question.
type side struct {
	n, wins       int
	sum, won, sq2 float64 // total weight, weight of the winners, sum of squared weights
}

func (d *side) add(r result) {
	d.n++
	d.sum += r.weight
	d.sq2 += r.weight * r.weight
	if r.win {
		d.wins++
		d.won += r.weight
	}
}

// rate is the weighted share that made money.
func (d side) rate() float64 { return d.won / d.sum }

// size is how many equally weighted trades would be as informative.
func (d side) size() float64 { return d.sum * d.sum / d.sq2 }

// Finding is the question that splits a person's trades most.
type Finding struct {
	Key     string  `json:"key"`
	Worse   bool    `json:"worse"` // trades with this setup did worse
	Title   string  `json:"title"`
	Detail  string  `json:"detail"`
	In      int     `json:"in"`
	InWins  int     `json:"inWins"`
	Out     int     `json:"out"`
	OutWins int     `json:"outWins"`
	Rate    float64 `json:"rate"`  // best guess: share of these trades that make money
	Lo      float64 `json:"lo"`    // 90% range for it
	Hi      float64 `json:"hi"`    //
	Other   float64 `json:"other"` // the share for the rest of their trades
	Luck    float64 `json:"luck"`  // chance a difference this big comes from luck alone
}

// FullTest is the check run from FullTrades trades: the question is picked on
// the earlier two-thirds of trades and checked on the later third it never
// saw, and the luck check must pass on all of them.
type FullTest struct {
	Passed  bool   `json:"passed"`
	Earlier int    `json:"earlier"`
	Later   int    `json:"later"`
	HeldUp  bool   `json:"heldUp"` // the later trades leaned the same way
	Text    string `json:"text"`
}

// Read is what the personal model can say so far.
type Read struct {
	Stage    string    `json:"stage"` // collecting | early | full
	Trades   int       `json:"trades"`
	Paper    int       `json:"paper"`
	Practice int       `json:"practice"`
	Early    int       `json:"early"`
	Full     int       `json:"full"`
	Clear    bool      `json:"clear"` // a hint stands out
	Finding  *Finding  `json:"finding,omitempty"`
	Test     *FullTest `json:"test,omitempty"`
}

type split struct {
	key     string
	in, out side
	gap     float64 // share winning with the setup − without
	ok      bool
}

// ask splits trades by their answer to one question.
func ask(key string, ss []Sample, rs []result) split {
	sp := split{key: key}
	for i, s := range ss {
		v, known := s.Answers[key]
		switch {
		case !known:
		case v:
			sp.in.add(rs[i])
		default:
			sp.out.add(rs[i])
		}
	}
	if sp.in.n > 0 && sp.out.n > 0 {
		sp.gap = sp.in.rate() - sp.out.rate()
	}
	return sp
}

// best finds the question with the biggest gap between trades with and
// without the setup (ties: the earlier question in Conds). It isn't ok when
// no question separates them at all.
func best(ss []Sample, rs []result) split {
	var top split
	for _, c := range Conds {
		sp := ask(c.Key, ss, rs)
		if sp.in.n < MinSide || sp.out.n < MinSide || sp.gap == 0 {
			continue
		}
		sp.ok = true
		if !top.ok || math.Abs(sp.gap) > math.Abs(top.gap)+1e-12 {
			top = sp
		}
	}
	return top
}

// luck reruns the search on shuffled results: the share of shuffles whose
// best gap is at least as big as the real one.
func luck(ss []Sample, gap float64) float64 {
	rng := rand.New(rand.NewSource(1))
	rs := results(ss) // a result keeps its weight: the two are related
	hits := 0
	for r := 0; r < shuffles; r++ {
		rng.Shuffle(len(rs), func(i, j int) { rs[i], rs[j] = rs[j], rs[i] })
		if b := best(ss, rs); b.ok && math.Abs(b.gap) >= math.Abs(gap)-1e-12 {
			hits++
		}
	}
	return float64(hits+1) / float64(shuffles+1)
}

// wilson is the 90% range for a share p seen in n trades.
func wilson(p, fn float64) (float64, float64) {
	z := 1.645
	d := 1 + z*z/fn
	c := (p + z*z/(2*fn)) / d
	h := z * math.Sqrt(p*(1-p)/fn+z*z/(4*fn*fn)) / d
	return math.Max(0, c-h), math.Min(1, c+h)
}

func finding(sp split, ss []Sample) *Finding {
	c := condByKey(sp.key)
	f := &Finding{Key: sp.key, Worse: sp.gap < 0, In: sp.in.n, InWins: sp.in.wins, Out: sp.out.n, OutWins: sp.out.wins,
		Rate: sp.in.rate(), Other: sp.out.rate()}
	f.Lo, f.Hi = wilson(f.Rate, sp.in.size())
	// The gap is against the person's other trades, so "tend to" needs the
	// share itself to be on that side of a half too.
	var verb string
	switch {
	case f.Worse && f.Rate < 0.5:
		verb = "tend to lose"
	case f.Worse:
		verb = "make money less often than your others"
	case f.Rate > 0.5:
		verb = "tend to make money"
	default:
		verb = "make money more often than your others"
	}
	f.Title = fmt.Sprintf("%s %s.", c.Subject, verb)
	f.Detail = fmt.Sprintf("%s: %d of %d made money. Otherwise, %d of %d did.", capFirst(c.Short), f.InWins, f.In, f.OutWins, f.Out)
	f.Luck = luck(ss, sp.gap)
	return f
}

// capFirst capitalises a sentence's first letter (digits and symbols stay).
func capFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// Model works out the personal model's read from a person's trades.
func Model(ss []Sample) Read {
	r := Read{Stage: "collecting", Trades: len(ss), Early: EarlyTrades, Full: FullTrades}
	for _, s := range ss {
		if s.Practice {
			r.Practice++
		} else {
			r.Paper++
		}
	}
	if len(ss) < EarlyTrades {
		return r
	}
	ss = append([]Sample(nil), ss...)
	sort.SliceStable(ss, func(i, j int) bool { return ss[i].At.Before(ss[j].At) })
	r.Stage = "early"
	cut := len(ss) * 2 / 3
	sp := best(ss, results(ss))
	if !sp.ok {
		if len(ss) >= FullTrades {
			r.Stage = "full"
			r.Test = &FullTest{Earlier: cut, Later: len(ss) - cut, Text: "Not passed: none of the questions split your winning trades from your losing ones."}
		}
		return r
	}
	r.Finding = finding(sp, ss)
	r.Clear = r.Finding.Luck < ClearLuck
	if len(ss) < FullTrades {
		return r
	}
	r.Stage = "full"
	early, later := ss[:cut], ss[cut:]
	t := &FullTest{Earlier: len(early), Later: len(later)}
	r.Test = t
	pick := best(early, results(early))
	if pick.ok {
		after := ask(pick.key, later, results(later))
		t.HeldUp = after.gap != 0 && (after.gap < 0) == (pick.gap < 0)
	}
	t.Passed = t.HeldUp && pick.key == sp.key && r.Finding.Luck < PassLuck
	switch {
	case t.Passed:
		t.Text = fmt.Sprintf("Passed: found on your first %d trades, it held up on the %d after, and luck is unlikely.", t.Earlier, t.Later)
	case !pick.ok:
		t.Text = fmt.Sprintf("Not passed: your first %d trades didn't split clearly on any question.", t.Earlier)
	case !t.HeldUp || pick.key != sp.key:
		t.Text = fmt.Sprintf("Not passed: what your first %d trades showed didn't hold up on the %d after.", t.Earlier, t.Later)
	default:
		t.Text = "Not passed: it held up on your later trades, but the difference could still be luck."
	}
	r.Clear = r.Clear || t.Passed
	return r
}
