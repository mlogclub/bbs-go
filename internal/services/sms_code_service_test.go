package services

import (
	"bbs-go/internal/models"
	"github.com/mlogclub/simple/common/dates"
	"gorm.io/gorm"
	"testing"
)

func smsFixture(t *testing.T, ttl int64) *gorm.DB {
	t.Helper()
	db := setupUserTokenTestDB(t)
	if err := db.AutoMigrate(&models.SmsCode{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.SmsCode{SmsId: "id", Phone: "123", Code: "123456", ExpireAt: dates.NowTimestamp() + ttl}).Error; err != nil {
		t.Fatal(err)
	}
	return db
}

func TestSMSExpiry(t *testing.T) {
	for _, ttl := range []int64{-1, 0, 60000} {
		smsFixture(t, ttl)
		phone, err := SmsCodeService.Verify("id", "123456")
		if ttl <= 0 && (err == nil || phone != "") || ttl > 0 && (err != nil || phone != "123") {
			t.Fatalf("ttl %d: %q %v", ttl, phone, err)
		}
	}
}
