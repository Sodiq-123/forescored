package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sodiq/financial-market/backend/internal/store"
)

// Validator is a request body that can check itself. The map holds a message
// a person can act on for each field that is wrong; empty means valid. Only
// the body itself is checked here; anything that needs the database or a
// price belongs in the handler.
type Validator interface {
	Valid(ctx context.Context) (problems map[string]string)
}

// maxBody is ample for every request the UI sends.
const maxBody = 64 << 10

// decode reads a JSON body into a T.
func decode[T any](r *http.Request) (T, error) {
	var v T
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&v); err != nil {
		return v, fmt.Errorf("decode json: %w", err)
	}
	return v, nil
}

// decodeOptional is decode for routes that also work with no body at all.
func decodeOptional[T any](r *http.Request) (T, error) {
	v, err := decode[T](r)
	if errors.Is(err, io.EOF) {
		return v, nil
	}
	return v, err
}

// encode writes v as JSON. It encodes before writing the status, so a value
// JSON can't hold (NaN, say) becomes an error instead of half a reply.
func encode[T any](w http.ResponseWriter, status int, v T) error {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode json: %w", err)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b) // fails only when the client has gone
	return nil
}

// body decodes the request into a T, replying 400 and returning false when
// it isn't JSON of that shape.
func body[T any](log *slog.Logger, w http.ResponseWriter, r *http.Request) (T, bool) {
	v, err := decode[T](r)
	if err != nil {
		respondError(log, w, r, http.StatusBadRequest, "invalid request")
		return v, false
	}
	return v, true
}

// validBody is body for a type that checks itself.
func validBody[T Validator](log *slog.Logger, w http.ResponseWriter, r *http.Request) (T, bool) {
	v, ok := body[T](log, w, r)
	if !ok {
		return v, false
	}
	return v, valid(log, w, r, v)
}

// valid replies 400 with the problems and returns false when v has any.
func valid(log *slog.Logger, w http.ResponseWriter, r *http.Request, v Validator) bool {
	problems := v.Valid(r.Context())
	if len(problems) == 0 {
		return true
	}
	all := ""
	for _, field := range slices.Sorted(maps.Keys(problems)) {
		switch {
		case strings.HasSuffix(all, "."):
			all += " "
		case all != "":
			all += "; "
		}
		all += problems[field]
	}
	respond(log, w, r, http.StatusBadRequest, map[string]any{"error": all, "problems": problems})
	return false
}

func respond[T any](log *slog.Logger, w http.ResponseWriter, r *http.Request, status int, v T) {
	if err := encode(w, status, v); err != nil {
		serverError(log, w, r, err)
	}
}

func respondOK(log *slog.Logger, w http.ResponseWriter, r *http.Request) {
	respond(log, w, r, http.StatusOK, map[string]bool{"ok": true})
}

// respondError sends a message written for the person using the app.
func respondError(log *slog.Logger, w http.ResponseWriter, r *http.Request, status int, msg string) {
	respond(log, w, r, status, map[string]string{"error": msg})
}

// serverError logs an unexpected failure and replies without its details,
// which can name tables, hosts and files.
func serverError(log *slog.Logger, w http.ResponseWriter, r *http.Request, err error) {
	if r.Context().Err() == nil { // otherwise the client left; nothing is wrong
		log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	}
	respondError(log, w, r, http.StatusInternalServerError, "Something went wrong on our side. Try again in a moment.")
}

// storeError replies 404 for a missing row and 500 for anything else.
func storeError(log *slog.Logger, w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, store.ErrNotFound) {
		respondError(log, w, r, http.StatusNotFound, "We couldn't find that. It may have been removed.")
		return
	}
	serverError(log, w, r, err)
}

// pathID reads the {id} in the route, replying 404 when it isn't a number.
func pathID(log *slog.Logger, w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		respondError(log, w, r, http.StatusNotFound, "We couldn't find that. It may have been removed.")
		return 0, false
	}
	return id, true
}

// isDate reports whether s is a calendar date like 2027-01-04.
func isDate(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
