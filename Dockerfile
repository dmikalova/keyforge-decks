# Build the binary. The templ output is committed, and the static files are
# embedded, so the Go build is the whole build. The binary links libwebp
# statically (CGO, the libwebp build tag) for the deck list image, so the
# result has no shared libraries and runs on a distroless static image.
FROM golang:1.27 AS build

RUN apt-get update \
    && apt-get install -y --no-install-recommends libwebp-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src

# Dependencies are copied first so a source-only change reuses the module layer.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# netgo and osusergo keep DNS and user lookups in Go, so the static link
# needs no glibc NSS modules.
# A static link needs the libraries that libwebp itself uses: sharpyuv and
# libm.
ENV CGO_ENABLED=1 GOOS=linux CGO_LDFLAGS="-lsharpyuv -lm"
RUN go build -trimpath -tags libwebp,netgo,osusergo \
    -ldflags='-s -w -linkmode external -extldflags "-static"' \
    -o /out/keyforge-decks ./cmd/keyforge-decks

# Run as a non-root user with no shell and no package manager.
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/keyforge-decks /keyforge-decks

EXPOSE 8080
USER nonroot:nonroot

ENTRYPOINT ["/keyforge-decks"]
