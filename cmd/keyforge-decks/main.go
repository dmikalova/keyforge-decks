// Command keyforge-decks serves the KeyForge deck search at
// decks.keyforge.cards. It loads the deck index before it listens, so the
// Cloud Run startup probe passes only when the index is ready
// (keyforge-data ADR 0009).
//
// With MODE=render, it serves the render service instead: it draws the deck
// list images for the site, and loads no index.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dmikalova/keyforge-data/deckdb"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/deckstore"
	"github.com/dmikalova/keyforge-data/rulingsfeed"
	"github.com/dmikalova/keyforge-ui/decklist"
	"github.com/dmikalova/mklv-ui/feedback"
	"google.golang.org/api/idtoken"

	"github.com/dmikalova/keyforge-decks/internal/cards"
	"github.com/dmikalova/keyforge-decks/internal/catalog"
	"github.com/dmikalova/keyforge-decks/internal/config"
	"github.com/dmikalova/keyforge-decks/internal/fixture"
	"github.com/dmikalova/keyforge-decks/internal/refresh"
	"github.com/dmikalova/keyforge-decks/internal/server"
	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

const (
	readHeaderTimeout = 10 * time.Second
	shutdownTimeout   = 20 * time.Second
	// loadTimeout bounds the snapshot download and the first delta apply.
	loadTimeout = 2 * time.Minute
	dbTimeout   = 30 * time.Second
	// dataAudience is the ID token audience of data.keyforge.cards.
	dataAudience = "https://data.keyforge.cards"
)

func main() {
	if err := run(); err != nil {
		slog.Error("keyforge-decks stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	secretsPath := flag.String(
		"secrets",
		config.DefaultSecretsPath,
		"path to the mounted config secret",
	)
	memoryQueue := flag.Bool(
		"memory-queue", false,
		"without a database, keep the refresh queue in memory, for local work",
	)
	devSignIn := flag.Bool(
		"dev-sign-in", false,
		"serve /dev/sign-in, which signs a test person in, for local work and the browser checks",
	)
	flag.Parse()

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(log)
	setMemoryLimit(log, os.ReadFile)

	cfg, err := config.Load(*secretsPath)
	if err != nil {
		return fmt.Errorf("load the configuration: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.Mode == config.ModeRender {
		return runRender(ctx, cfg, log)
	}

	loadCtx, cancelLoad := context.WithTimeout(ctx, loadTimeout)
	defer cancelLoad()

	x, err := loadIndex(loadCtx, cfg, log)
	if err != nil {
		return err
	}

	var (
		delta catalog.Delta
		queue refresh.Queue
	)

	if cfg.DatabaseURL != "" {
		dbCtx, cancelDB := context.WithTimeout(ctx, dbTimeout)
		db, err := deckdb.Open(dbCtx, cfg.DatabaseURL)
		if err != nil {
			cancelDB()

			return err
		}
		defer db.Close()

		// The crawler makes the tables too. Making them here removes the
		// race with a crawler that has not started yet. A database that is
		// down is not fatal: the snapshot serves, and the next apply tries
		// again.
		if err := db.Migrate(dbCtx); err != nil {
			log.Warn("make the deck tables", "error", err)
		}

		cancelDB()

		delta, queue = db, db

		if url := os.Getenv(refresh.RunURLEnv); url != "" {
			queue = refresh.NewWaking(ctx, queue, url, dataAudience, log)
		}
	} else {
		log.Warn("no DATABASE_URL_TRANSACTION: live deck updates and refreshes are off")

		if *memoryQueue {
			queue = refresh.NewMemory()
		}
	}

	cat := catalog.New(x, delta, log)

	// The first apply runs before the server listens, so the first page has
	// the decks after the snapshot. A failed apply is not fatal: the next
	// request tries again.
	if cat.Live() {
		if _, err := cat.Apply(loadCtx); err != nil {
			log.Warn("first deck delta apply", "error", err)
		}

		cat.TrackUnique()
	}

	fb := server.Feedback(cfg.DiscordWebhook, log)
	if !fb.Enabled() {
		log.Warn("no DISCORD_WEBHOOK: the feedback form is off")
	}

	ds := cards.NewSource(cfg.DatasetURL, nil, log)
	if cfg.DatasetURL == "" {
		log.Warn(
			"no DATASET_URL: the packets are those of the index, and the related cards are off",
		)
	}

	// The snapshot has the packets of the Menagerie decks. The index finds
	// them again for a dataset with other packets. Each new dataset also
	// brings its card data, such as a new architect, into the index.
	ds.OnLoad(func(d *cards.Data) {
		x.SetPackets(d.Packets())

		if n := x.RefreshCards(d.Cards()); n > 0 {
			log.Info("index cards refreshed", "cards", n)
		}
	})

	go ds.Run(ctx, cards.DefaultInterval)

	// The card views and the deck pages show the published rulings that
	// learn writes to the public bucket. Without the dataset, as in local
	// work, they are off too.
	var rulings server.Rulings

	if cfg.DatasetURL != "" {
		rl := rulingsfeed.NewLoader(os.Getenv("RULINGS_URL"), log)
		if err := rl.Refresh(loadCtx); err != nil {
			log.Warn("read the rulings feed", "error", err)
		}

		go rl.Run(ctx)

		rulings = rl
	}

	qe := feedback.NewQueryErrors("decks.keyforge.cards", log)
	go qe.Run(ctx)

	track, closeTrack := openTracking(ctx, cfg.TrackingURL, *memoryQueue, log)
	defer closeTrack()

	opts := server.Options{
		Catalog: cat, Queue: queue, Feedback: fb, Logger: log, Cards: ds, Rulings: rulings,
		Render:      remoteRender(ctx, cfg.RenderURL, log),
		QueryErrors: qe,
		Tracking:    track,
		AccountData: server.AccountDataVerifier(cfg.AccountDataCallers),
	}

	if *devSignIn {
		auth, h, err := server.DevSignIn()
		if err != nil {
			return err
		}

		log.Warn("/dev/sign-in is on: a test person can sign in")

		opts.Auth, opts.DevSignIn = auth, h
	}

	app := server.New(opts)
	go app.WarmImages(ctx)
	go app.WarmShares(ctx)

	h := app.Handler()
	app.WarmStatic(ctx)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           h,
		ReadHeaderTimeout: readHeaderTimeout,
	}

	return serve(ctx, srv, log, "decks", x.Header().Decks)
}

// runRender serves the render service: the deck list images for the site.
// It loads no deck index and no database.
func runRender(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	rs := server.NewRender(server.RenderOptions{Logger: log})
	go rs.Warm(ctx)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           rs.Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
	}

	return serve(ctx, srv, log, "mode", cfg.Mode)
}

// remoteRender returns the draw in the render service at url, with an ID
// token for it. Without the URL, or without credentials for an ID token as
// in local work, it returns nil: the site draws the images itself.
func remoteRender(
	ctx context.Context,
	url string,
	log *slog.Logger,
) func(context.Context, decklist.Deck) ([]byte, error) {
	if url == "" {
		log.Info("no " + config.RenderURLEnv + ": the site draws the deck list images")

		return nil
	}

	client, err := idtoken.NewClient(ctx, url)
	if err != nil {
		log.Warn("no ID token: the site draws the deck list images", "error", err)

		return nil
	}

	log.Info("the render service draws the deck list images", "url", url)

	return server.RemoteRender(client, url)
}

// loadIndex loads the deck index: DECK_INDEX_FILE, then DECK_INDEX_URL,
// then the fixture for local work. A bucket without a snapshot is fatal.
func loadIndex(ctx context.Context, cfg config.Config, log *slog.Logger) (*deckindex.Index, error) {
	start := time.Now()

	var (
		x     *deckindex.Index
		err   error
		src   string
		stats deckstore.LoadStats
	)

	switch {
	case cfg.IndexFile != "":
		src = cfg.IndexFile
		x, err = catalog.LoadFile(cfg.IndexFile)
	case cfg.IndexURL != "":
		src = cfg.IndexURL
		x, stats, err = catalog.LoadStore(ctx, cfg.IndexURL)
	default:
		src = "fixture"

		log.Warn("neither " + config.IndexFileEnv + " nor " + config.IndexURLEnv +
			" is set: using the fixture index")

		x, err = fixture.Index()
	}

	if err != nil {
		return nil, err
	}

	h := x.Header()
	log.Info("deck index loaded",
		"source", src, "version", h.Version, "decks", h.Decks, "seq", h.DeltaSeq,
		"built", h.Built, "ms", time.Since(start).Milliseconds(),
		"wait_ms", stats.Wait.Milliseconds())

	return x, nil
}

// serve listens until the context ends, then shuts the server down.
func serve(ctx context.Context, srv *http.Server, log *slog.Logger, attrs ...any) error {
	errs := make(chan error, 1)

	go func() {
		log.Info("listening", append([]any{"addr", srv.Addr}, attrs...)...)

		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errs <- err
		}
	}()

	select {
	case err := <-errs:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
		log.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shut down: %w", err)
	}

	return nil
}

// openTracking opens the store of the deck data of each person. Without the
// URL, the deck tracking is off, or in memory for local work. A database
// that does not answer at start is not fatal: the pool connects later.
func openTracking(
	ctx context.Context,
	url string,
	memory bool,
	log *slog.Logger,
) (tracking.Store, func()) {
	if url == "" {
		if memory {
			log.Warn("no DECKS_DATABASE_URL_TRANSACTION: the deck tracking is in memory")

			return tracking.NewMemory(), func() {}
		}

		log.Warn("no DECKS_DATABASE_URL_TRANSACTION: the deck tracking is off")

		return nil, func() {}
	}

	dbCtx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()

	pg, err := tracking.Open(dbCtx, url)
	if err != nil {
		log.Warn("open the deck tracking database: the deck tracking is off", "error", err)

		return nil, func() {}
	}

	return pg, pg.Close
}
