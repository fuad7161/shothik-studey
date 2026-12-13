# shothik. production image: one static Go binary with templates, CSS, JS
# and migrations embedded. Final image is ~20 MB and runs as non-root.

# ── build ────────────────────────────────────────────────────────────────
FROM golang:1.25-alpine AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOTOOLCHAIN=local
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/web ./cmd/web

# ── run ──────────────────────────────────────────────────────────────────
# distroless/static has CA certificates (needed for TLS to Supabase) and nothing else
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/web /web
ENV APP_ENV=prod \
    PORT=8080 \
    AUTO_MIGRATE=1 \
    DB_MAX_CONNS=5
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/web"]
