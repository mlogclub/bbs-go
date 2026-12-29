package migrations

import (
	"bbs-go/internal/models/constants"
	"bbs-go/internal/pkg/config"
	"regexp"
	"testing"
)

var (
	arabicPattern = regexp.MustCompile(`\p{Arabic}`)
	hanPattern    = regexp.MustCompile(`\p{Han}`)
)

func TestArabicSeedData(t *testing.T) {
	previous := config.Instance
	t.Cleanup(func() { config.Instance = previous })
	config.Instance = &config.Config{Language: config.LanguageArEG}

	check := func(text string) {
		t.Helper()
		if !arabicPattern.MatchString(text) || hanPattern.MatchString(text) {
			t.Errorf("expected Arabic seed text, got %q", text)
		}
	}

	seed := seedForLanguage()
	for _, role := range seed.Roles {
		check(role.Name)
		check(role.Remark)
	}
	for _, category := range seed.Categories {
		check(category.Name)
	}
	for _, sysConfig := range seed.SysConfigs {
		if sysConfig.Name != "" {
			check(sysConfig.Name)
			check(sysConfig.Description)
		}
		switch sysConfig.Key {
		case constants.SysConfigSiteTitle, constants.SysConfigSiteDescription:
			check(sysConfig.Value.(string))
		case constants.SysConfigSiteNavs:
			for _, nav := range sysConfig.Value.([]map[string]string) {
				check(nav["title"])
			}
		}
	}

	taskSeed := taskSeedForLanguage()
	for _, level := range taskSeed.Levels {
		check(level.Title)
	}
	for _, badge := range taskSeed.Badges {
		check(badge.Title)
		check(badge.Description)
	}
	for _, task := range taskSeed.Tasks {
		check(task.Title)
		check(task.Description)
	}

	for _, metadata := range []func() (string, string){
		smtpConfigMetaByLanguage,
		attachmentConfigMetaByLanguage,
		aboutPageConfigMetaByLanguage,
		footerLinksMetaByLanguage,
	} {
		name, description := metadata()
		if hanPattern.MatchString(name + description) {
			t.Errorf("unexpected Chinese metadata: %q, %q", name, description)
		}
	}
}
