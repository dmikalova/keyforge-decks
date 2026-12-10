// Package config loads the runtime settings of keyforge-decks.
//
// Cloud Run delivers every secret as one JSON object mounted at
// /secrets/config.json by the cloud-run-app module. Nothing sensitive arrives
// through the environment. Without the file, as in local work, the site runs
// without the database and without the feedback form.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// DefaultSecretsPath is where the cloud-run-app module mounts the config
// secret.
const DefaultSecretsPath = "/secrets/config.json"

// The environment variables.
const (
	// IndexURLEnv is the gs:// URL of the deck index manifest.
	IndexURLEnv = "DECK_INDEX_URL"
	// IndexFileEnv is a local index file. It wins over IndexURLEnv, for
	// local work.
	IndexFileEnv = "DECK_INDEX_FILE"
	// DatasetURLEnv is the URL of the pointer file of the card dataset
	// (card.LatestPath): the Menagerie packets and the related cards.
	// Empty turns them off.
	DatasetURLEnv = "DATASET_URL"
	// RenderURLEnv is the https URL of the render service. The site sends
	// the deck list images to it. Empty draws them in the site.
	RenderURLEnv = "RENDER_URL"
	// AccountDataCallersEnv lists the service account emails that may call
	// the account data endpoints: the login service. Empty turns every call
	// away.
	AccountDataCallersEnv = "ACCOUNT_DATA_CALLERS"
	// ModeEnv selects what the process serves: the site (empty) or the
	// render service (ModeRender).
	ModeEnv     = "MODE"
	portEnv     = "PORT"
	defaultPort = "8080"
)

// ModeRender is the mode of the render service: it draws the deck list
// images for the site, and loads no deck index.
const ModeRender = "render"

// Config is the resolved runtime configuration.
type Config struct {
	// DatabaseURL is the Postgres URL of the keyforge_data role: the
	// deck_delta rows and the refresh queue. Empty turns both off.
	DatabaseURL string
	// TrackingURL is the Postgres URL of the keyforge_decks role: the deck
	// data of each person. Empty turns the deck tracking off.
	TrackingURL string
	// DiscordWebhook is the webhook of the feedback form. Empty turns the
	// form off.
	DiscordWebhook string
	// IndexURL is the gs:// URL of the deck index manifest.
	IndexURL string
	// IndexFile is a local index file. It wins over IndexURL.
	IndexFile string
	// DatasetURL is the URL of the card dataset pointer. Empty turns the
	// packets and the related cards off.
	DatasetURL string
	// RenderURL is the URL of the render service. Empty draws the deck
	// list images in the site.
	RenderURL string
	// AccountDataCallers are the service account emails that may call the
	// account data endpoints.
	AccountDataCallers []string
	// Mode is empty for the site, or ModeRender.
	Mode string
	Port string
}

// secrets mirrors the JSON that the cloud-run-app module writes.
type secrets struct {
	DatabaseURLTransaction string `json:"DATABASE_URL_TRANSACTION"`
	DecksURLTransaction    string `json:"DECKS_DATABASE_URL_TRANSACTION"`
	DiscordWebhook         string `json:"DISCORD_WEBHOOK"`
}

// Load reads the mounted secret and the environment, then validates both. A
// missing secrets file is not an error.
func Load(path string) (Config, error) {
	if path == "" {
		path = DefaultSecretsPath
	}

	s, err := readSecrets(path)
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		DatabaseURL:        strings.TrimSpace(s.DatabaseURLTransaction),
		TrackingURL:        strings.TrimSpace(s.DecksURLTransaction),
		DiscordWebhook:     strings.TrimSpace(s.DiscordWebhook),
		IndexURL:           strings.TrimSpace(os.Getenv(IndexURLEnv)),
		IndexFile:          strings.TrimSpace(os.Getenv(IndexFileEnv)),
		DatasetURL:         strings.TrimSpace(os.Getenv(DatasetURLEnv)),
		RenderURL:          strings.TrimSpace(os.Getenv(RenderURLEnv)),
		Mode:               strings.TrimSpace(os.Getenv(ModeEnv)),
		AccountDataCallers: callers(os.Getenv(AccountDataCallersEnv)),
		Port:               os.Getenv(portEnv),
	}

	if cfg.Port == "" {
		cfg.Port = defaultPort
	}

	return cfg, cfg.validate()
}

func readSecrets(path string) (secrets, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if errors.Is(err, fs.ErrNotExist) {
		return secrets{}, nil
	}

	if err != nil {
		return secrets{}, fmt.Errorf("open the secrets directory of %s: %w", path, err)
	}
	defer func() { _ = root.Close() }()

	raw, err := root.ReadFile(filepath.Base(path))
	if errors.Is(err, fs.ErrNotExist) {
		return secrets{}, nil
	}

	if err != nil {
		return secrets{}, fmt.Errorf("read the secrets file %s: %w", path, err)
	}

	var s secrets
	if err := json.Unmarshal(raw, &s); err != nil {
		return secrets{}, fmt.Errorf("parse the secrets file %s: %w", path, err)
	}

	return s, nil
}

func (c Config) validate() error {
	if c.DiscordWebhook != "" && !strings.HasPrefix(c.DiscordWebhook, "https://") {
		return errors.New("DISCORD_WEBHOOK is not an https URL")
	}

	if c.IndexURL != "" && !strings.HasPrefix(c.IndexURL, "gs://") {
		return errors.New(IndexURLEnv + " is not a gs:// URL")
	}

	if c.RenderURL != "" && !strings.HasPrefix(c.RenderURL, "https://") {
		return errors.New(RenderURLEnv + " is not an https URL")
	}

	if c.Mode != "" && c.Mode != ModeRender {
		return fmt.Errorf("%s is %q, not empty or %q", ModeEnv, c.Mode, ModeRender)
	}

	return nil
}

// callers splits a list of service account emails at commas and spaces,
// in lower case.
func callers(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == ',' || r == ' ' })
}
