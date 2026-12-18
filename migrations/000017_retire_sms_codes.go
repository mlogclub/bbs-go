package migrations

import (
	"bbs-go/internal/models"
	"github.com/mlogclub/simple/sqls"
)

func retirePendingSMSCodes() error {
	return sqls.DB().Model(&models.SmsCode{}).Where("status = 0").UpdateColumn("status", 1).Error
}
