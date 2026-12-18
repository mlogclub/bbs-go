package services

import (
	"bbs-go/internal/models"
	"bbs-go/internal/pkg/locales"
	"bbs-go/internal/pkg/params"
	"bbs-go/internal/pkg/sms"
	"bbs-go/internal/repositories"

	"crypto/rand"
	"errors"
	"math/big"
	"strconv"
	"strings"

	"github.com/mlogclub/simple/common/dates"
	"github.com/mlogclub/simple/common/strs"
	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

var SmsCodeService = newSmsCodeService()

func newSmsCodeService() *smsCodeService {
	return &smsCodeService{}
}

type smsCodeService struct {
}

func (s *smsCodeService) Get(id int64) *models.SmsCode {
	return repositories.SmsCodeRepository.Get(sqls.DB(), id)
}

func (s *smsCodeService) Take(where ...interface{}) *models.SmsCode {
	return repositories.SmsCodeRepository.Take(sqls.DB(), where...)
}

func (s *smsCodeService) Find(cnd *sqls.Cnd) []models.SmsCode {
	return repositories.SmsCodeRepository.Find(sqls.DB(), cnd)
}

func (s *smsCodeService) FindOne(cnd *sqls.Cnd) *models.SmsCode {
	return repositories.SmsCodeRepository.FindOne(sqls.DB(), cnd)
}

func (s *smsCodeService) FindPageByParams(params *params.QueryParams) (list []models.SmsCode, paging *sqls.Paging) {
	return repositories.SmsCodeRepository.FindPageByParams(sqls.DB(), params)
}

func (s *smsCodeService) FindPageByCnd(cnd *sqls.Cnd) (list []models.SmsCode, paging *sqls.Paging) {
	return repositories.SmsCodeRepository.FindPageByCnd(sqls.DB(), cnd)
}

func (s *smsCodeService) Count(cnd *sqls.Cnd) int64 {
	return repositories.SmsCodeRepository.Count(sqls.DB(), cnd)
}

func (s *smsCodeService) Create(t *models.SmsCode) error {
	return repositories.SmsCodeRepository.Create(sqls.DB(), t)
}

func (s *smsCodeService) Update(t *models.SmsCode) error {
	return repositories.SmsCodeRepository.Update(sqls.DB(), t)
}

func (s *smsCodeService) Updates(id int64, columns map[string]interface{}) error {
	return repositories.SmsCodeRepository.Updates(sqls.DB(), id, columns)
}

func (s *smsCodeService) UpdateColumn(id int64, name string, value interface{}) error {
	return repositories.SmsCodeRepository.UpdateColumn(sqls.DB(), id, name, value)
}

func (s *smsCodeService) Delete(id int64) {
	repositories.SmsCodeRepository.Delete(sqls.DB(), id)
}

type SmsCode struct {
	Code  string
	Phone string
}

func generateSMSCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "", err
	}
	return strconv.Itoa(100000 + int(n.Int64())), nil
}

func (s *smsCodeService) SendSms(phone string) (string, error) {
	phone = strings.TrimSpace(phone)
	if _, busy := pendingSMS.LoadOrStore(phone, true); busy {
		return "", errors.New(locales.Get("sms.rate_limit"))
	}
	defer pendingSMS.Delete(phone)
	if !allowSMS(phone, true) {
		return "", errors.New(locales.Get("sms.rate_limit"))
	}
	smsId := strs.UUID()
	cfg := SysConfigService.GetLoginConfig().SmsLogin.Aliyun

	code, err := generateSMSCode()
	if err != nil {
		return "", err
	}
	if err := sms.SendSmsCode(cfg, phone, code); err != nil {
		return "", err
	}

	now := dates.NowTimestamp()
	if err := saveSMSCode(&models.SmsCode{SmsId: smsId, Phone: phone, Code: code, ExpireAt: now + 60000, CreateTime: now}); err != nil {
		return "", err
	}
	return smsId, nil
}

func saveSMSCode(code *models.SmsCode) error {
	return sqls.DB().Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.SmsCode{}).Where("phone = ? AND status = 0", code.Phone).UpdateColumn("status", 1).Error; err != nil {
			return err
		}
		return tx.Create(code).Error
	})
}

const maxSMSFailures = 5

func (s *smsCodeService) Verify(smsId, code string) (string, error) {
	invalid := func() error { return errors.New(locales.Get("sms.code_invalid")) }
	smsCode := s.FindOne(sqls.NewCnd().Where("sms_id = ? and status = 0 and expire_at > ? and failed_attempts < ?", smsId, dates.NowTimestamp(), maxSMSFailures))
	if smsCode == nil || !allowSMS(smsCode.Phone, false) {
		return "", invalid()
	}

	active := sqls.DB().Model(&models.SmsCode{}).
		Where("id = ? AND status = 0 AND expire_at > ? AND failed_attempts < ?", smsCode.Id, dates.NowTimestamp(), maxSMSFailures)
	if smsCode.Code != code {
		if err := active.UpdateColumn("failed_attempts", gorm.Expr("failed_attempts + 1")).Error; err != nil {
			return "", invalid()
		}
		return "", invalid()
	}
	result := active.UpdateColumn("status", 1)
	if result.Error != nil || result.RowsAffected != 1 {
		return "", invalid()
	}
	return smsCode.Phone, nil
}
