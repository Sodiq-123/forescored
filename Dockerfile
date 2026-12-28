# syntax=docker/dockerfile:1
# Forescored in one image: the Go server, which also serves the built React UI.
# Build: docker build -t forescored .   (deploy/compose.yml does this for you)

FROM node:22-alpine AS web
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM golang:1.26-alpine AS api
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/forescored ./cmd/server

# distroless/static has CA certificates and time-zone data, and nothing else:
# no shell, no package manager, runs as a non-root user.
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=api /out/forescored /app/forescored
COPY --from=web /src/frontend/dist /app/frontend/dist
ENV ADDR=:8080 FRONTEND_DIR=/app/frontend/dist
EXPOSE 8080
ENTRYPOINT ["/app/forescored"]
