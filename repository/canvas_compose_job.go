package repository

import (
	"errors"

	"github.com/yypyyd/infinite-canvas/model"
	"gorm.io/gorm"
)

func CreateCanvasComposeJob(job model.CanvasComposeJob) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Create(&job).Error
}

func GetCanvasComposeJob(userID, id string) (model.CanvasComposeJob, bool, error) {
	db, err := DB()
	if err != nil {
		return model.CanvasComposeJob{}, false, err
	}
	var item model.CanvasComposeJob
	err = db.Where("user_id = ? AND id = ?", userID, id).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.CanvasComposeJob{}, false, nil
	}
	return item, err == nil, err
}

func SucceedCanvasComposeJob(id, resultJSON, updatedAt string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Model(&model.CanvasComposeJob{}).
		Where("id = ? AND status = ?", id, "running").
		Updates(map[string]any{"status": "success", "result_json": resultJSON, "error_message": "", "updated_at": updatedAt}).Error
}

func FailCanvasComposeJob(id, message, updatedAt string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Model(&model.CanvasComposeJob{}).
		Where("id = ? AND status = ?", id, "running").
		Updates(map[string]any{"status": "failed", "error_message": message, "updated_at": updatedAt}).Error
}

func PruneUserCanvasComposeJobs(userID, before string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Where("user_id = ? AND status <> ? AND updated_at < ?", userID, "running", before).Delete(&model.CanvasComposeJob{}).Error
}

func FailInterruptedCanvasComposeJobs(message, updatedAt string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Model(&model.CanvasComposeJob{}).
		Where("status = ?", "running").
		Updates(map[string]any{"status": "failed", "error_message": message, "updated_at": updatedAt}).Error
}
