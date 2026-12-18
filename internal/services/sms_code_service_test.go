package services

import (
	"bbs-go/internal/models"
	"fmt"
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

func TestSMSConsumeOnce(t *testing.T) {
	smsFixture(t, 60000)
	results := make(chan error, 10)
	for range 10 {
		go func() { _, err := SmsCodeService.Verify("id", "123456"); results <- err }()
	}
	successes := 0
	for range 10 {
		if <-results == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("got %d successful redemptions", successes)
	}
}

func TestSMSFailureBudget(t *testing.T) {
	for _, n := range []int{4, 5, 6} {
		smsFixture(t, 60000)
		for range n {
			if _, err := SmsCodeService.Verify("id", "000000"); err == nil {
				t.Fatal("accepted wrong code")
			}
		}
		_, err := SmsCodeService.Verify("id", "123456")
		if (err == nil) != (n < 5) {
			t.Fatalf("after %d errors: %v", n, err)
		}
	}
}

func TestSMSCodeFormat(t *testing.T) {
	for range 100 {
		code, err := generateSMSCode()
		if err != nil || len(code) != 6 || code < "100000" || code > "999999" {
			t.Fatalf("unexpected format: %q %v", code, err)
		}
	}
}

func TestSMSReplacement(t *testing.T) {
	db := smsFixture(t, 60000)
	next := models.SmsCode{SmsId: "id", Phone: "123", Code: "654321", ExpireAt: dates.NowTimestamp() + 60000}
	if saveSMSCode(&next) == nil {
		t.Fatal("duplicate ID should fail")
	}
	var active int64
	if err := db.Model(&models.SmsCode{}).Where("status = 0").Count(&active).Error; err != nil || active != 1 {
		t.Fatal("failed replacement did not roll back")
	}
	next.SmsId = "new"
	if err := saveSMSCode(&next); err != nil {
		t.Fatal(err)
	}
	if _, err := SmsCodeService.Verify("id", "123456"); err == nil {
		t.Fatal("old code accepted")
	}
	if _, err := SmsCodeService.Verify("new", "654321"); err != nil {
		t.Fatal(err)
	}
}

func TestSMSPhoneLimits(t *testing.T) {
	db := smsFixture(t, 60000)
	now := dates.NowTimestamp()
	for i := range 10 {
		row := models.SmsCode{SmsId: fmt.Sprint(i), Phone: "123", CreateTime: now - 61000, Status: 1, FailedAttempts: 1}
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if allowSMS("123", false) || !allowSMS("456", true) {
		t.Fatal("failure limit not isolated by phone")
	}
	if err := db.Model(&models.SmsCode{}).Where("phone = ?", "123").Update("create_time", now-700000).Error; err != nil {
		t.Fatal(err)
	}
	if !allowSMS("123", false) || allowSMS("123", true) {
		t.Fatal("daily send limit or failure reset incorrect")
	}
	if err := db.Create(&models.SmsCode{SmsId: "recent", Phone: "456", CreateTime: now}).Error; err != nil {
		t.Fatal(err)
	}
	if allowSMS("456", true) || !allowSMS("456", false) {
		t.Fatal("cooldown should only block resends")
	}
}
