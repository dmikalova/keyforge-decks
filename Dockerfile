# Build the binary. The templ output is committed, and the static files are
# embedded, so the Go build is the whole build. CGO is off so the result runs
# on a distroless static image. The nodynamic tag keeps the WebP encoder
# (gen2brain/webp) on its Go code: without it, purego links the binary to
# the dynamic loader, which the static image does not have.
FROM golang:1.27 AS build

WORKDIR /src

# Dependencies are copied first so a source-only change reuses the module layer.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

ENV CGO_ENABLED=0 GOOS=linux
RUN go build -trimpath -tags nodynamic -ldflags="-s -w" -o /out/keyforge-decks ./cmd/keyforge-decks

# Run as a non-root user with no shell and no package manager.
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/keyforge-decks /keyforge-decks

EXPOSE 8080
USER nonroot:nonroot

ENTRYPOINT ["/keyforge-decks"]
