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
	portEnv       = "PORT"
	defaultPort   = "8080"
)

// Config is the resolved runtime configuration.
type Config struct {
	// DatabaseURL is the Postgres URL of the keyforge_data role: the
	// deck_delta rows and the refresh queue. Empty turns both off.
	DatabaseURL string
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
	Port       string
}

// secrets mirrors the JSON that the cloud-run-app module writes.
type secrets struct {
	DatabaseURLTransaction string `json:"DATABASE_URL_TRANSACTION"`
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
		DatabaseURL:    strings.TrimSpace(s.DatabaseURLTransaction),
		DiscordWebhook: strings.TrimSpace(s.DiscordWebhook),
		IndexURL:       strings.TrimSpace(os.Getenv(IndexURLEnv)),
		IndexFile:      strings.TrimSpace(os.Getenv(IndexFileEnv)),
		DatasetURL:     strings.TrimSpace(os.Getenv(DatasetURLEnv)),
		Port:           os.Getenv(portEnv),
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

	return nil
}
