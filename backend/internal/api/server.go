// Package api exposes the engine over a JSON HTTP API and serves the built
// React frontend. NewServer builds the handler, routes.go lists every route,
// and each handleX function takes exactly what its route needs.
package api

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/sodiq/financial-market/backend/internal/alert"
	"github.com/sodiq/financial-market/backend/internal/earnings"
	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/fundamentals"
	"github.com/sodiq/financial-market/backend/internal/journal"
	"github.com/sodiq/financial-market/backend/internal/learn"
	"github.com/sodiq/financial-market/backend/internal/mail"
	"github.com/sodiq/financial-market/backend/internal/pooled"
	"github.com/sodiq/financial-market/backend/internal/research"
	"github.com/sodiq/financial-market/backend/internal/scheduler"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/strategies"
	"github.com/sodiq/financial-market/backend/internal/token"
	"github.com/sodiq/financial-market/backend/internal/tracker"
)

// Config is the part of the settings the HTTP layer uses.
type Config struct {
	Signup         string // invite | open
	SetupCode      string // creates the first (admin) account; see handleSignup
	SecureCookie   bool   // the site is served over HTTPS
	TrustedProxies int    // reverse proxies in front; see auth.ClientIP
	AppURL         string // for links in emails and invites
	DefaultWatch   []string
	MemberAIRuns   int    // per day
	MemberResearch int    // per calendar month
	FrontendDir    string // built UI; empty serves the API alone
}

// Background runs a task that outlives the request that asked for it. The
// task must return when its context is cancelled, at shutdown.
type Background func(task func(ctx context.Context))

// NewServer returns the whole service: every route, wrapped in the
// middleware that applies to all of them. Tests pass nil for what they
// don't use.
func NewServer(
	log *slog.Logger,
	cfg Config,
	background Background,
	st *store.Store,
	mailer *mail.Sender,
	eng *engine.Engine,
	scanner *engine.Scanner,
	trk *tracker.Tracker,
	sched *scheduler.Scheduler,
	models *pooled.Trainer,
	earn *earnings.Service, // nil when switched off
	tokens *token.Service,
	jr *journal.Service,
	lrn *learn.Service,
	alerts *alert.Notifier,
	rs *research.Service, // nil without an Anthropic key
	fund *fundamentals.Service,
	strat *strategies.Service,
) http.Handler {
	mux := http.NewServeMux()
	addRoutes(mux, log, cfg, background, st, mailer, eng, scanner, trk, sched, models, earn, tokens, jr, lrn, alerts, rs, fund, strat)
	var handler http.Handler = mux
	handler = requireCSRFHeader(log, handler)
	handler = securityHeaders(handler)
	handler = logRequests(log, handler)
	return handler
}
