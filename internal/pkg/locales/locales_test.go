package locales

import (
	"bbs-go/internal/pkg/config"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/spf13/viper"
)

var verbPattern = regexp.MustCompile(`%[a-z]`)

func readLocale(t *testing.T, name string) *viper.Viper {
	t.Helper()
	v := viper.New()
	v.SetConfigFile(filepath.Join("..", "..", "..", "locales", name+".yml"))
	if err := v.ReadInConfig(); err != nil {
		t.Fatalf("read locale %s: %v", name, err)
	}
	return v
}

func TestLocalesMatchEnglish(t *testing.T) {
	english := readLocale(t, string(config.LanguageEnUS))
	keys := english.AllKeys()
	slices.Sort(keys)

	for _, language := range []config.Language{config.LanguageZhCN, config.LanguageZhTW, config.LanguageArEG} {
		t.Run(string(language), func(t *testing.T) {
			locale := readLocale(t, string(language))
			got := locale.AllKeys()
			slices.Sort(got)
			if !slices.Equal(got, keys) {
				t.Fatalf("keys differ from en-US: got %d, want %d", len(got), len(keys))
			}
			for _, key := range keys {
				if locale.GetString(key) == "" {
					t.Errorf("%s is empty", key)
				}
				want := verbPattern.FindAllString(english.GetString(key), -1)
				if verbs := verbPattern.FindAllString(locale.GetString(key), -1); !slices.Equal(verbs, want) {
					t.Errorf("%s: format verbs %v, want %v", key, verbs, want)
				}
			}
		})
	}
}
