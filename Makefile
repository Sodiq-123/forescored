.PHONY: dev backend frontend build run test fingerprints

# Backend API on :8080 and Vite dev server on :5173 (open http://localhost:5173)
dev:
	@echo "Starting backend (:8080) and frontend (:5173)…"
	@(cd backend && go run ./cmd/server) & (cd frontend && npm run dev)

backend:
	cd backend && go run ./cmd/server

frontend:
	cd frontend && npm run dev

# Single binary that also serves the built UI: http://localhost:8080
build:
	cd frontend && npm install && npm run build
	cd backend && go build -o bin/market-oracle ./cmd/server

# On a Mac, keep it from dozing off while the app runs on mains power, so the daily
# forecasts aren't missed. A closed lid still puts it to sleep.
run: build
	@cd backend && if command -v caffeinate >/dev/null; then caffeinate -s -w $$$$ & fi; exec ./bin/market-oracle

test:
	cd backend && go vet ./... && go test ./...
	cd frontend && npx tsc -b && npm run lint && npm test

# Seal the day's public forecasts before their results are known; then commit and push record/.
fingerprints:
	cd backend && go run ./cmd/server -fingerprints ../record

# Quick terminal analysis, e.g. make analyze SYM=NVDA
analyze:
	cd backend && go run ./cmd/server -analyze $(SYM)
