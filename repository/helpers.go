package repository

import (
	"errors"

	"github.com/yypyyd/infinite-canvas/model"
	"gorm.io/gorm"
)

func findOne[T any](db *gorm.DB, query string, args ...any) (T, bool, error) {
	var item T
	err := db.Where(query, args...).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return item, false, nil
	}
	return item, err == nil, err
}

func listPaged[T any](tx *gorm.DB, q model.Query, order string) ([]T, int64, error) {
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []T
	err := tx.Order(order).Offset(q.Offset()).Limit(q.PageSize).Find(&items).Error
	return items, total, err
}

func applyJSONTagsFilter(tx *gorm.DB, tags []string) *gorm.DB {
	if len(tags) == 0 {
		return tx
	}
	var expr string
	switch tx.Dialector.Name() {
	case "mysql":
		expr = "JSON_CONTAINS(tags, JSON_QUOTE(?))"
	case "postgres":
		expr = "jsonb_exists(tags::jsonb, ?)"
	default:
		expr = "EXISTS (SELECT 1 FROM json_each(tags) WHERE value = ?)"
	}
	condition := tx.Session(&gorm.Session{NewDB: true})
	for _, tag := range tags {
		condition = condition.Or(expr, tag)
	}
	return tx.Where(condition)
}

func isActiveFilterOption(value string) bool {
	return value != "" && value != "全部" && value != "all"
}
