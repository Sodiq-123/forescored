package api

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sodiq/financial-market/backend/internal/auth"
	"github.com/sodiq/financial-market/backend/internal/mail"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/tracker"
)

type inviteAsk struct {
	Email string `json:"email"`
}

func (q inviteAsk) Valid(context.Context) map[string]string {
	if err := checkEmail(q.Email); err != nil {
		return map[string]string{"email": err.Error()}
	}
	return nil
}

// handleInviteAsk puts someone on the list of people who want an invite. The
// reply is the same whether or not the address is already on it or has an
// account, so it can't be used to find out who is registered.
func handleInviteAsk(log *slog.Logger, cfg Config, st *store.Store, lim *limits) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ok, wait := lim.askIP.Allow(auth.ClientIP(r, cfg.TrustedProxies)); !ok {
			tooMany(log, w, r, "Too many invite requests from this network.", wait)
			return
		}
		req, ok := validBody[inviteAsk](log, w, r)
		if !ok {
			return
		}
		err := st.AddInviteRequest(r.Context(), req.Email)
		if errors.Is(err, store.ErrInviteRequestsFull) {
			log.Warn("invite request refused: too many are waiting for an answer", "max", store.MaxInviteRequests)
			respondError(log, w, r, http.StatusServiceUnavailable, "The waiting list is full right now. Please try again in a few days.")
			return
		}
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respondOK(log, w, r)
	})
}

func handleInviteRequests(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqs, err := st.InviteRequests(r.Context())
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, reqs)
	})
}

// handleInviteRequester invites the person behind a request. The link is in
// the reply even when it was emailed, because only its hash is stored.
func handleInviteRequester(log *slog.Logger, cfg Config, st *store.Store, mailer *mail.Sender) http.Handler {
	type response struct {
		Link    string `json:"link"`
		Emailed bool   `json:"emailed"`
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(log, w, r)
		if !ok {
			return
		}
		code, hash, err := auth.NewToken()
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		email, err := st.InviteRequester(r.Context(), id, hash, time.Now().AddDate(0, 0, store.RequestInviteDays), uid(r))
		if err != nil {
			storeError(log, w, r, err)
			return
		}
		res := response{Link: inviteLink(cfg, code)}
		if mailer.Enabled() {
			if err := sendInviteEmail(mailer, email, res.Link); err != nil {
				// Mail servers often repeat the address in their errors.
				log.Warn("invite email not sent", "request", id, "err", strings.ReplaceAll(err.Error(), email, "(address)"))
			} else {
				res.Emailed = true
			}
		}
		respond(log, w, r, http.StatusOK, res)
	})
}

func sendInviteEmail(mailer *mail.Sender, to, link string) error {
	return mailer.Send(to, "Your Forescored invite",
		"You asked for an invite to Forescored. Here it is.\n\n"+
			"Create your account here (the link works once, for "+strconv.Itoa(store.RequestInviteDays)+" days):\n"+link+
			"\n\nIf you didn't ask, ignore this email: no account is made unless you use the link.")
}

func handleInviteRequestDelete(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(log, w, r)
		if !ok {
			return
		}
		respondAdmin(log, w, r, st.DeleteInviteRequest(r.Context(), id))
	})
}

// publicRecord fetches the track record for a signed-out reader, replying
// and returning false when it can't.
func publicRecord(log *slog.Logger, w http.ResponseWriter, r *http.Request, cfg Config, trk *tracker.Tracker, lim *limits) (*tracker.PublicRecord, bool) {
	if ok, wait := lim.publicIP.Allow(auth.ClientIP(r, cfg.TrustedProxies)); !ok {
		tooMany(log, w, r, "Too many requests from this network.", wait)
		return nil, false
	}
	rec, err := trk.Public(r.Context())
	if err != nil {
		serverError(log, w, r, err)
		return nil, false
	}
	return rec, true
}

func handlePublicRecord(log *slog.Logger, cfg Config, trk *tracker.Tracker, lim *limits) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rec, ok := publicRecord(log, w, r, cfg, trk, lim); ok {
			respond(log, w, r, http.StatusOK, rec)
		}
	})
}

// handlePublicRecordCSV sends every scored forecast that counts, so anyone
// can check the figures.
func handlePublicRecordCSV(log *slog.Logger, cfg Config, trk *tracker.Tracker, lim *limits) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec, ok := publicRecord(log, w, r, cfg, trk, lim)
		if !ok {
			return
		}
		num := func(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
		// Left empty where it wasn't forecast or recorded.
		opt := func(f *float64) string {
			if f == nil {
				return ""
			}
			return num(*f)
		}
		yes := func(b *bool) string {
			if b == nil {
				return ""
			}
			return strconv.FormatBool(*b)
		}
		var buf bytes.Buffer
		out := csv.NewWriter(&buf)
		_ = out.Write([]string{"symbol", "horizon", "madeOn", "scoredOn", "signal", "status", "pUp", "return", "right", "method", "called", "sizeChance", "sizeLimit", "sizeWarned", "sizePassed",
			"class", "asOf", "usualRate", "sizeBase", "low", "high", "insideRange", "onClose"})
		for _, f := range rec.Scored {
			_ = out.Write([]string{f.Symbol, f.Horizon, f.MadeOn, f.ScoredOn, f.Signal, f.Status, num(f.PUp), num(f.Return), strconv.FormatBool(f.Right),
				strconv.Itoa(f.Method), strconv.FormatBool(f.Called), opt(f.SizeChance), opt(f.SizeLimit), yes(f.SizeWarned), yes(f.SizePassed),
				f.Class, f.AsOf, opt(f.UsualRate), opt(f.SizeBase), opt(f.Low), opt(f.High), yes(f.Inside), yes(f.OnClose)})
		}
		out.Flush()
		if err := out.Error(); err != nil {
			serverError(log, w, r, err)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="forescored-track-record.csv"`)
		_, _ = w.Write(buf.Bytes()) // fails only when the client has gone
	})
}
