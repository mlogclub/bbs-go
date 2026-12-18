package migrations

import (
	"testing"

	"bbs-go/internal/models"
	"github.com/glebarez/sqlite"
	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestSMSUpgrade(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: "t_", SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	sqls.SetDB(db)
	if err := db.Exec("CREATE TABLE t_sms_code (id INTEGER PRIMARY KEY, sms_id TEXT, phone TEXT, code TEXT, expire_at INTEGER, status INTEGER, create_time INTEGER)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO t_sms_code(id,status) VALUES(1,0),(2,1)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.SmsCode{}); err != nil {
		t.Fatal(err)
	}
	if err := retirePendingSMSCodes(); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&models.SmsCode{}).Where("status = 1 AND failed_attempts = 0").Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("migrated %d rows: %v", count, err)
	}
}
