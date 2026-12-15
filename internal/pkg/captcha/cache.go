package captcha

import (
	"sync"
	"time"

	"github.com/goburrow/cache"
	"github.com/wenlng/go-captcha/v2/rotate"
)

var captchaCache cache.Cache
var consumeMu sync.Mutex

func init() {
	captchaCache = cache.New(
		cache.WithMaximumSize(1000),
		cache.WithExpireAfterWrite(10*time.Minute),
	)
}

// consume 在校验前取出并作废，保证并发请求中也只有一次尝试机会。
func consume(captchaId string) *rotate.Block {
	consumeMu.Lock()
	defer consumeMu.Unlock()
	if v, ok := captchaCache.GetIfPresent(captchaId); ok {
		captchaCache.Invalidate(captchaId)
		return v.(*rotate.Block)
	}
	return nil
}

func Set(captchaId string, captcha *rotate.Block) {
	captchaCache.Put(captchaId, captcha)
}
