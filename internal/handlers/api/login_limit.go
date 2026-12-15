package api

import (
	"crypto/sha256"
	"strings"
	"sync"
	"time"

	"github.com/goburrow/cache"
)

const (
	accountLimit = 10
	ipLimit      = 60
)

var passwordAttempts = newLoginLimiter(time.Minute)

type loginLimiter struct {
	mu     sync.Mutex
	counts cache.Cache
}

func newLoginLimiter(window time.Duration) *loginLimiter {
	return &loginLimiter{counts: cache.New(cache.WithMaximumSize(20000), cache.WithExpireAfterWrite(window))}
}

// 使用固定长度的键，避免在内存中长期保留用户提交的登录名。
func (l *loginLimiter) counter(key string) *int {
	hash := sha256.Sum256([]byte(key))
	id := string(hash[:])
	if value, ok := l.counts.GetIfPresent(id); ok {
		return value.(*int)
	}
	n := new(int)
	l.counts.Put(id, n)
	return n
}

// 每个进程独立计数。只信任连接对端地址，反向代理后的请求共享代理额度。
// 失败保留计数到固定窗口结束，成功只释放本次预留，不影响其他请求。
func (l *loginLimiter) reserve(username, ip string) (success func(), ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	peer := l.counter("ip:" + ip)
	if *peer >= ipLimit {
		return nil, false
	}
	account := l.counter("account:" + strings.ToLower(strings.TrimSpace(username)))
	if *account >= accountLimit {
		return nil, false
	}
	*peer++
	*account++
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		*peer--
		*account--
	}, true
}
