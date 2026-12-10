package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func write(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestLoad(t *testing.T) {
	t.Setenv(IndexURLEnv, "gs://bucket/decks/index/manifest.json")
	t.Setenv(IndexFileEnv, "")
	t.Setenv(portEnv, "")
	t.Setenv(RenderURLEnv, " https://render.test ")
	t.Setenv(ModeEnv, ModeRender)
	t.Setenv(
		AccountDataCallersEnv,
		" Login-Run@p.iam.gserviceaccount.com, o@p.iam.gserviceaccount.com ",
	)

	cfg, err := Load(
		write(
			t,
			`{"DATABASE_URL_TRANSACTION":"postgres://x","DISCORD_WEBHOOK":" https://discord.test/hook ",`+
				`"DECKS_DATABASE_URL_TRANSACTION":" postgres://decks "}`,
		),
	)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.DatabaseURL != "postgres://x" || cfg.TrackingURL != "postgres://decks" ||
		cfg.DiscordWebhook != "https://discord.test/hook" ||
		cfg.IndexURL != "gs://bucket/decks/index/manifest.json" || cfg.Port != defaultPort ||
		cfg.RenderURL != "https://render.test" || cfg.Mode != ModeRender ||
		!slices.Equal(cfg.AccountDataCallers, []string{
			"login-run@p.iam.gserviceaccount.com", "o@p.iam.gserviceaccount.com",
		}) {
		t.Errorf("cfg = %+v", cfg)
	}
}

func TestLoadWithoutSecrets(t *testing.T) {
	t.Setenv(IndexURLEnv, "")
	t.Setenv(IndexFileEnv, "decks.kfdi.zst")
	t.Setenv(portEnv, "9000")

	for _, path := range []string{
		filepath.Join(t.TempDir(), "none.json"),
		filepath.Join(t.TempDir(), "nodir", "none.json"),
	} {
		cfg, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}

		if cfg.DatabaseURL != "" || cfg.TrackingURL != "" || cfg.IndexFile != "decks.kfdi.zst" ||
			cfg.Port != "9000" {
			t.Errorf("cfg = %+v", cfg)
		}
	}
}

func TestLoadErrors(t *testing.T) {
	t.Setenv(IndexFileEnv, "")
	t.Setenv(IndexURLEnv, "")

	if _, err := Load(write(t, `not json`)); err == nil {
		t.Error("bad JSON loads")
	}

	if _, err := Load(write(t, `{"DISCORD_WEBHOOK":"http://plain"}`)); err == nil {
		t.Error("a plain http webhook loads")
	}

	t.Setenv(IndexURLEnv, "https://example.com/manifest.json")

	if _, err := Load(write(t, `{}`)); err == nil {
		t.Error("a non-gs index URL loads")
	}

	t.Setenv(IndexURLEnv, "")
	t.Setenv(RenderURLEnv, "http://render.test")

	if _, err := Load(write(t, `{}`)); err == nil {
		t.Error("a plain http render URL loads")
	}

	t.Setenv(RenderURLEnv, "")
	t.Setenv(ModeEnv, "draw")

	if _, err := Load(write(t, `{}`)); err == nil {
		t.Error("an unknown mode loads")
	}

	t.Setenv(ModeEnv, "")

	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "config.json"), 0o700); err != nil {
		t.Fatal(err)
	}

	t.Setenv(IndexURLEnv, "")

	if _, err := Load(filepath.Join(dir, "config.json")); err == nil {
		t.Error("a directory loads as the secrets file")
	}
}

func TestDefaultPath(t *testing.T) {
	t.Setenv(IndexURLEnv, "")

	// The default path does not exist on a developer machine or in CI, so
	// Load gives the empty secrets.
	if _, err := os.Stat(DefaultSecretsPath); err == nil {
		t.Skip("the default secrets file exists here")
	}

	if _, err := Load(""); err != nil {
		t.Error(err)
	}
}
