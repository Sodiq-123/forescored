package api

import (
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

// addRoutes is the map of the whole service.
//
// Routes on mux work signed out. Everything else goes on api, which needs a
// session: a route added there can't be left open by mistake.
func addRoutes(
	mux *http.ServeMux,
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
	earn *earnings.Service,
	tokens *token.Service,
	jr *journal.Service,
	lrn *learn.Service,
	alerts *alert.Notifier,
	rs *research.Service,
	fund *fundamentals.Service,
	strat *strategies.Service,
) {
	lim := newLimits()
	api := http.NewServeMux()
	signedIn := newSignedIn(log, st, cfg.SecureCookie)
	adminOnly := newAdminOnly(log)

	// Open to everyone
	mux.Handle("GET /healthz", handleHealthz(log, st))
	mux.Handle("GET /api/auth/config", handleAuthConfig(log, cfg, st, mailer))
	mux.Handle("GET /api/auth/invite", handleInviteCheck(log, cfg, st))
	mux.Handle("POST /api/auth/signup", handleSignup(log, cfg, st, lim))
	mux.Handle("POST /api/auth/login", handleLogin(log, cfg, st, lim))
	mux.Handle("POST /api/auth/logout", handleLogout(log, cfg, st))
	mux.Handle("POST /api/auth/forgot", handleForgot(log, cfg, st, mailer, lim, background))
	mux.Handle("POST /api/auth/reset", handleReset(log, cfg, st, lim))
	mux.Handle("POST /api/invite-requests", handleInviteAsk(log, cfg, st, lim))
	mux.Handle("GET /api/public/track-record", handlePublicRecord(log, cfg, trk, lim))
	mux.Handle("GET /api/public/track-record.csv", handlePublicRecordCSV(log, cfg, trk, lim))
	mux.Handle("/api/", signedIn(api))
	mux.Handle("/", handleFrontend(cfg.FrontendDir))

	// Account and profile
	api.Handle("GET /api/auth/me", handleMe(log, st))
	api.Handle("PUT /api/account", handleAccountUpdate(log, st, lim))
	api.Handle("PUT /api/account/password", handlePasswordChange(log, st, lim))
	api.Handle("PUT /api/account/prefs", handlePrefsSave(log, st))
	api.Handle("GET /api/account/sessions", handleSessions(log, st))
	api.Handle("DELETE /api/account/sessions/{id}", handleSessionRevoke(log, st))
	api.Handle("GET /api/account/export", handleAccountExport(log, st, jr, lrn))
	api.Handle("POST /api/account/delete", handleAccountDelete(log, cfg, st, lim))
	api.Handle("GET /api/profile", handleProfile(log, st))
	api.Handle("PUT /api/profile", handleProfileSave(log, cfg, st, eng, background))
	api.Handle("GET /api/profile/quiz", handleQuiz(log))

	// Today, reports and the watchlist
	api.Handle("GET /api/today", handleToday(log, st))
	api.Handle("POST /api/today/step", handleTodayStep(log, st))
	api.Handle("GET /api/status", handleStatus(log, eng, scanner, sched, models, earn, alerts))
	api.Handle("GET /api/search", handleSearch(log, eng))
	api.Handle("GET /api/quote", handleQuote(log, jr))
	api.Handle("GET /api/report/{symbol}", handleReport(log, st))
	api.Handle("POST /api/report/{symbol}/run", handleReportRun(log, cfg, st, eng, lim))
	api.Handle("GET /api/report/{symbol}/history", handleReportHistory(log, st))
	api.Handle("GET /api/reports/{id}", handleReportByID(log, st))
	api.Handle("POST /api/replay/{symbol}", handleReplay(log, st, eng, lim))
	api.Handle("POST /api/replay/{symbol}/series", handleReplaySeries(log, eng, lim))
	api.Handle("GET /api/watchlist", handleWatchlist(log, st))
	api.Handle("POST /api/watchlist", handleWatchAdd(log, st, eng, tokens))
	api.Handle("DELETE /api/watchlist/{symbol}", handleWatchRemove(log, st))
	api.Handle("GET /api/watchlist/tokens", handleWatchTokens(log, st))

	// Scans, models and the track record
	api.Handle("GET /api/scan/universes", handleUniverses(log))
	api.Handle("GET /api/scan/progress", handleScanProgress(log, scanner))
	api.Handle("GET /api/scan/latest", handleScanLatest(log, st))
	api.Handle("GET /api/models", handleModels(log, models, earn))
	api.Handle("GET /api/rankings", handleRankings(log, models))
	api.Handle("GET /api/track-record", handleTrackRecord(log, trk))
	api.Handle("GET /api/fundamentals/{symbol}", handleBusinessVsPrice(log, eng, fund, strat))
	api.Handle("GET /api/levels/{symbol}", handleChartLevels(log, eng, strat))
	api.Handle("GET /api/strategies", handleStrategies(log, strat))

	// Tokens and research
	api.Handle("GET /api/token/{address}", handleToken(log, st, tokens, lim))
	api.Handle("GET /api/token/{address}/ranks", handleTokenRanks(log, tokens, models))
	api.Handle("GET /api/token-search", handleTokenSearch(log, tokens))
	api.Handle("GET /api/coin-search", handleCoinSearch(log, tokens))
	api.Handle("GET /api/research", handleResearchOverview(log, cfg, st, eng, tokens, rs))
	api.Handle("GET /api/research/report/{id}", handleResearchReport(log, st))
	api.Handle("GET /api/research/{subject}", handleResearchSubject(log, cfg, st, eng, tokens, rs))
	api.Handle("POST /api/research/{subject}", handleResearchStart(log, cfg, st, rs))

	// Journal, practice and learning
	api.Handle("GET /api/journal", handleJournal(log, jr))
	api.Handle("POST /api/journal", handleJournalOpen(log, st, tokens, jr, lrn))
	api.Handle("POST /api/journal/{id}/close", handleJournalClose(log, st, jr))
	api.Handle("DELETE /api/journal/{id}", handleJournalDelete(log, st))
	api.Handle("PUT /api/journal/settings", handleJournalSettings(log, jr))
	api.Handle("GET /api/practice", handlePractice(log, lrn))
	api.Handle("POST /api/practice/start", handlePracticeStart(log, lrn, lim))
	api.Handle("POST /api/practice/{id}", handlePracticeDecide(log, lrn))
	api.Handle("GET /api/learn", handleLearned(log, lrn))
	api.Handle("POST /api/learn/event", handleLearnEvent(log, lrn))
	api.Handle("GET /api/learn/suggestion", handleSuggestion(log, lrn))
	api.Handle("POST /api/learn/suggestion/{id}", handleSuggestionAnswer(log, lrn))
	api.Handle("PUT /api/learn/prefs", handleLearnPrefs(log, lrn))
	api.Handle("POST /api/learn/forget", handleLearnForget(log, lrn))
	api.Handle("GET /api/learn/export", handleLearnExport(log, st, lrn))
	api.Handle("GET /api/learn/reminders", handleReminders(log, lrn))
	api.Handle("POST /api/learn/reminders", handleReminderAnswer(log, lrn))

	// Admins only
	api.Handle("GET /api/admin/users", adminOnly(handleUsers(log, st)))
	api.Handle("PUT /api/admin/users/{id}", adminOnly(handleUserUpdate(log, st)))
	api.Handle("DELETE /api/admin/users/{id}", adminOnly(handleUserDelete(log, st)))
	api.Handle("POST /api/admin/users/{id}/reset-link", adminOnly(handleUserResetLink(log, cfg, st)))
	api.Handle("GET /api/admin/invites", adminOnly(handleInvites(log, st)))
	api.Handle("POST /api/admin/invites", adminOnly(handleInviteCreate(log, cfg, st)))
	api.Handle("DELETE /api/admin/invites/{id}", adminOnly(handleInviteRevoke(log, st)))
	api.Handle("GET /api/admin/invite-requests", adminOnly(handleInviteRequests(log, st)))
	api.Handle("POST /api/admin/invite-requests/{id}/invite", adminOnly(handleInviteRequester(log, cfg, st, mailer)))
	api.Handle("DELETE /api/admin/invite-requests/{id}", adminOnly(handleInviteRequestDelete(log, st)))
	api.Handle("GET /api/llm/usage", adminOnly(handleLLMUsage(log, st)))
	api.Handle("POST /api/alerts/test", adminOnly(handleAlertTest(log, alerts)))
	api.Handle("POST /api/run-all", adminOnly(handleRunAll(log, sched, background)))
	api.Handle("POST /api/scan", adminOnly(handleScanStart(log, st, scanner, background)))
	api.Handle("POST /api/track-record/resolve", adminOnly(handleResolve(log, trk)))
	api.Handle("POST /api/models/train", adminOnly(handleTrain(log, models, background)))
	api.Handle("POST /api/earnings/backfill", adminOnly(handleBackfill(log, earn, background)))
	api.Handle("POST /api/strategies/run", adminOnly(handleStrategyRun(log, strat)))

	api.Handle("/", handleNoSuchRoute(log))
}
