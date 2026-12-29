package config

import "testing"

func TestSetDbDefaultsSetsDefaultLogLevel(t *testing.T) {
	var cfg DBConfig

	SetDbDefaults(&cfg)

	if cfg.LogLevel != DefaultDBLogLevel {
		t.Fatalf("expected default db log level %q, got %q", DefaultDBLogLevel, cfg.LogLevel)
	}
}

func TestLanguageIsValid(t *testing.T) {
	for _, language := range []Language{LanguageZhCN, LanguageZhTW, LanguageEnUS, LanguageArEG} {
		if !language.IsValid() {
			t.Errorf("expected %q to be valid", language)
		}
	}
	for _, language := range []Language{"", "ar", "fr-FR"} {
		if language.IsValid() {
			t.Errorf("expected %q to be invalid", language)
		}
	}
}
