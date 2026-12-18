package api

import (
	"sync"
	"time"

	"github.com/goburrow/cache"
)

// A coarse per-process backstop. Shared proxies can represent many users.
var smsIPCounts = cache.New(cache.WithMaximumSize(10000), cache.WithExpireAfterWrite(time.Minute))
var smsIPMu sync.Mutex

func allowSMSIP(ip string, sending bool) bool {
	limit, key := 300, "verify:"+ip
	if sending {
		limit, key = 60, "send:"+ip
	}
	smsIPMu.Lock()
	defer smsIPMu.Unlock()
	v, ok := smsIPCounts.GetIfPresent(key)
	if !ok {
		count := 1
		smsIPCounts.Put(key, &count)
		return true
	}
	count := v.(*int)
	if *count >= limit {
		return false
	}
	*count++
	return true
}
