package services

import (
	"bbs-go/internal/models"
	"github.com/mlogclub/simple/sqls"
	"sync"
	"time"
)

var pendingSMS sync.Map

// Count previous challenges too, so resending does not reset the failure budget.
func allowSMS(phone string, sending bool) bool {
	now := time.Now().UnixMilli()
	var stats struct{ Sent, LastSent, Failures int64 }
	err := sqls.DB().Model(&models.SmsCode{}).
		Select("COUNT(*) AS sent, COALESCE(MAX(create_time),0) AS last_sent, COALESCE(SUM(CASE WHEN create_time > ? THEN failed_attempts ELSE 0 END),0) AS failures", now-time.Minute.Milliseconds()*10).
		Where("phone = ? AND create_time > ?", phone, now-(24*time.Hour).Milliseconds()).Scan(&stats).Error
	if err != nil || stats.Failures >= 10 {
		return false
	}
	return !sending || (stats.Sent < 10 && now-stats.LastSent >= 60000)
}
