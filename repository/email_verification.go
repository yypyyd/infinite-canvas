package repository

import (
	"errors"

	"github.com/yypyyd/infinite-canvas/model"
	"gorm.io/gorm"
)

var ErrEmailVerificationUnavailable = errors.New("email verification is unavailable")

func CreateVerifiedUserWithCreditLog(user model.User, organization model.Organization, membership model.OrganizationMember, audit model.OrganizationAuditLog, log *model.CreditLog, verificationID string, codeHash string, now string, maxAttempts int, inviterIDs ...string) (model.User, error) {
	db, err := DB()
	if err != nil {
		return user, err
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.EmailVerification{}).
			Where("id = ? AND code_hash = ? AND used_at = ? AND expires_at > ? AND attempts < ?", verificationID, codeHash, "", now, maxAttempts).
			Update("used_at", now)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrEmailVerificationUnavailable
		}
		if err := assignUserNumber(tx, &user); err != nil {
			return err
		}
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		if len(inviterIDs) > 0 && inviterIDs[0] != "" {
			result := tx.Model(&model.User{}).Where("id = ? AND status = ?", inviterIDs[0], model.UserStatusActive).UpdateColumn("aff_count", gorm.Expr("aff_count + 1"))
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return errors.New("inviter not found")
			}
		}
		if err := tx.Create(&organization).Error; err != nil {
			return err
		}
		if err := tx.Create(&membership).Error; err != nil {
			return err
		}
		if err := tx.Create(&audit).Error; err != nil {
			return err
		}
		if log == nil {
			return nil
		}
		log.Balance = user.Credits
		return tx.Create(log).Error
	})
	return user, err
}

func ResetUserPasswordWithEmailVerification(userID string, passwordHash string, verificationID string, codeHash string, verificationNow string, userUpdatedAt string, maxAttempts int) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		verification := tx.Model(&model.EmailVerification{}).
			Where("id = ? AND code_hash = ? AND used_at = ? AND expires_at > ? AND attempts < ?", verificationID, codeHash, "", verificationNow, maxAttempts).
			Update("used_at", verificationNow)
		if verification.Error != nil {
			return verification.Error
		}
		if verification.RowsAffected != 1 {
			return ErrEmailVerificationUnavailable
		}
		user := tx.Model(&model.User{}).
			Where("id = ? AND status <> ? AND role <> ?", userID, model.UserStatusBan, model.UserRoleAdmin).
			Updates(map[string]any{
				"password":      passwordHash,
				"token_version": gorm.Expr("token_version + 1"),
				"updated_at":    userUpdatedAt,
			})
		if user.Error != nil {
			return user.Error
		}
		if user.RowsAffected != 1 {
			return ErrEmailVerificationUnavailable
		}
		return nil
	})
}

func GetEmailVerification(id string) (model.EmailVerification, bool, error) {
	db, err := DB()
	if err != nil {
		return model.EmailVerification{}, false, err
	}
	item := model.EmailVerification{}
	err = db.Where("id = ?", id).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.EmailVerification{}, false, nil
	}
	return item, err == nil, err
}

func SaveEmailVerification(item model.EmailVerification) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Save(&item).Error
}

func DeleteExpiredEmailVerifications(before string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Where("expires_at <= ?", before).Delete(&model.EmailVerification{}).Error
}

func DeleteEmailVerification(id string, codeHash string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Where("id = ? AND code_hash = ?", id, codeHash).Delete(&model.EmailVerification{}).Error
}

func IncrementEmailVerificationAttempts(id string, codeHash string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Model(&model.EmailVerification{}).
		Where("id = ? AND code_hash = ? AND used_at = ?", id, codeHash, "").
		UpdateColumn("attempts", gorm.Expr("attempts + 1")).Error
}

func CountRecentEmailVerificationsByIP(ip string, since string) (int64, error) {
	db, err := DB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = db.Model(&model.EmailVerification{}).Where("request_ip = ? AND sent_at >= ?", ip, since).Count(&total).Error
	return total, err
}
