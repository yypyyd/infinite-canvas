package repository

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/glebarez/sqlite"
	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/yypyyd/infinite-canvas/config"
	"github.com/yypyyd/infinite-canvas/model"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var promptCategories = []model.PromptCategory{
	{Category: "jeremy-product-photography", Name: "商品摄影灵感 · CC0", Description: "JeremyGDM 整理的商品主图、细节、场景、食品与营销海报提示词", GithubURL: "https://github.com/JeremyGDM/awesome-ai-product-photography-prompts", Remote: true},
	{Category: "joesai-commercial-prompts", Name: "商业商品图 · GPT Image 2", Description: "JoeSai 整理的 MIT 商业商品图、行业视觉与电商转化提示词", GithubURL: "https://github.com/a245800347-max/awesome-gpt-image-2-commercial-prompts", Remote: true},
	{Category: "awesome-muse-prompts", Name: "Muse 视频与生图灵感 · MIT", Description: "Muse AI 整理的 MIT 视频与生图提示词库，含中文提示词、专题分类与视频预览", GithubURL: "https://github.com/museaigen/awesome-muse-prompts", Remote: true},
}

var (
	db     *gorm.DB
	dbOnce sync.Once
	dbErr  error
)

func sqliteWriteConflict(err error) bool {
	var sqliteErr interface{ Code() int }
	if errors.As(err, &sqliteErr) {
		// SQLite extended codes (including BUSY_SNAPSHOT) retain their primary code.
		switch sqliteErr.Code() & 0xff {
		case 5, 6: // SQLITE_BUSY, SQLITE_LOCKED
			return true
		}
	}
	return false
}

func transactionWithSQLiteRetry(db *gorm.DB, fn func(*gorm.DB) error) error {
	for attempt := 0; ; attempt++ {
		scoped, pending := withAgentEventNotifications(db)
		err := scoped.Transaction(fn)
		if err == nil {
			pending.flush()
		}
		if err == nil || db.Dialector.Name() != "sqlite" || !sqliteWriteConflict(err) || attempt >= 5 {
			return err
		}
		time.Sleep(time.Duration(attempt+1) * 400 * time.Millisecond)
	}
}

// DB 初始化并返回全局数据库连接。
func DB() (*gorm.DB, error) {
	dbOnce.Do(func() {
		driver := strings.ToLower(strings.TrimSpace(config.Cfg.StorageDriver))
		if driver == "" {
			driver = "sqlite"
		}
		dsn := config.Cfg.DatabaseDSN
		if driver == "sqlite" && dsn != ":memory:" {
			_ = os.MkdirAll(filepath.Dir(dsn), 0755)
		}
		if isPostgresDriver(driver) {
			dbErr = ensurePostgresDatabase(dsn)
			if dbErr != nil {
				return
			}
		}
		if driver == "mysql" {
			dbErr = ensureMySQLDatabase(dsn)
			if dbErr != nil {
				return
			}
		}
		db, dbErr = gorm.Open(dialector(driver, dsn), &gorm.Config{})
		if dbErr != nil {
			return
		}
		// File-backed SQLite is shared by the API and both workers. WAL allows
		// session and status reads while a workspace write is in progress.
		if driver == "sqlite" && !strings.Contains(dsn, ":memory:") && !strings.Contains(dsn, "mode=memory") {
			var mode string
			dbErr = db.Raw("PRAGMA journal_mode=WAL").Scan(&mode).Error
			if dbErr != nil {
				return
			}
			if !strings.EqualFold(mode, "wal") {
				dbErr = errors.New("failed to enable SQLite WAL")
				return
			}
			for _, pragma := range []string{
				"PRAGMA busy_timeout=5000",
				"PRAGMA synchronous=NORMAL",
				"PRAGMA cache_size=-32000",
				"PRAGMA temp_store=MEMORY",
			} {
				_ = db.Exec(pragma).Error
			}
		}
		if sqlDB, err := db.DB(); err == nil {
			if driver == "sqlite" {
				if strings.Contains(dsn, ":memory:") || strings.Contains(dsn, "mode=memory") {
					sqlDB.SetMaxOpenConns(1)
					sqlDB.SetMaxIdleConns(1)
				} else {
					sqlDB.SetMaxOpenConns(8)
					sqlDB.SetMaxIdleConns(8)
				}
			} else {
				sqlDB.SetMaxOpenConns(32)
				sqlDB.SetMaxIdleConns(16)
				sqlDB.SetConnMaxLifetime(30 * time.Minute)
				sqlDB.SetConnMaxIdleTime(5 * time.Minute)
			}
		}
		dbErr = db.AutoMigrate(
			&model.User{},
			&model.UserNumberSequence{},
			&model.UserPricingDiscount{},
			&model.UserAPIKey{},
			&model.Organization{},
			&model.OrganizationMember{},
			&model.OrganizationInvitation{},
			&model.OrganizationAuditLog{},
			&model.OrganizationEmailOutbox{},
			&model.Brand{},
			&model.Product{},
			&model.ProductSKU{},
			&model.ProductionTemplate{},
			&model.ProductionTemplateVersion{},
			&model.BatchProductionJob{},
			&model.BatchProductionTemplateSelection{},
			&model.BatchProductionItem{},
			&model.BatchProductionSnapshot{},
			&model.VideoProject{},
			&model.VideoProjectVersion{},
			&model.VideoRenderJob{},
			&model.DramaProject{},
			&model.DramaAsset{},
			&model.DramaVolume{},
			&model.DramaSourceChapter{},
			&model.DramaEpisode{},
			&model.DramaShot{},
			&model.DramaShotTake{},
			&model.EmailVerification{},
			&model.CreditLog{},
			&model.PaymentOrder{},
			&model.BalanceLog{},
			&model.ReferralCommission{},
			&model.CheckIn{},
			&model.RedemptionCode{},
			&model.GenerationTask{},
			&model.AgentSession{},
			&model.AgentMessage{},
			&model.AgentRun{},
			&model.AgentStep{},
			&model.AgentEvent{},
			&model.AgentMemory{},
			&model.AgentRunSnapshot{},
			&model.AgentPlanStep{},
			&model.AgentFeedback{},
			&model.UserFile{},
			&model.UserFileReference{},
			&model.UserFileUploadReservation{},
			&model.UserFileUploadRateLimit{},
			&model.UserObjectDeletion{},
			&model.UserProject{},
			&model.UserAsset{},
			&model.UserGenerationRecord{},
			&model.UserProjectVersion{},
			&model.UserWorkspaceState{},
			&model.UserPreference{},
			&model.UserTextProvider{},
			&model.UserMCPServer{},
			&model.CanvasComposeJob{},
			&model.Prompt{},
			&model.Asset{},
			&model.Setting{},
		)
		if dbErr == nil {
			dbErr = initializeUserNumbers(db)
		}
		if dbErr == nil {
			dbErr = dropLegacyWorkspaceUniqueIndexes(db)
		}
		if dbErr == nil {
			dbErr = backfillLegacyOrganizationData(db)
		}
		if dbErr == nil {
			dbErr = deleteOtherPromptCategories(db)
		}
		if dbErr == nil {
			dbErr = repairUserTextProviderModels(db)
		}
	})
	return db, dbErr
}

func dropLegacyWorkspaceUniqueIndexes(db *gorm.DB) error {
	for _, item := range []struct {
		model any
		name  string
	}{
		{model: &model.UserAsset{}, name: "idx_user_asset"},
		{model: &model.UserGenerationRecord{}, name: "idx_user_generation_record"},
	} {
		if db.Migrator().HasIndex(item.model, item.name) {
			if err := db.Migrator().DropIndex(item.model, item.name); err != nil {
				return err
			}
		}
	}
	return nil
}

func backfillLegacyOrganizationData(db *gorm.DB) error {
	tables := []any{
		&model.GenerationTask{},
		&model.UserFile{},
		&model.UserProject{},
		&model.UserAsset{},
		&model.UserGenerationRecord{},
		&model.UserProjectVersion{},
	}
	userIDSet := map[string]struct{}{}
	for _, item := range tables {
		var missingUserIDs []string
		if err := db.Model(item).
			Where("(organization_id = '' OR organization_id IS NULL) AND user_id <> ''").
			Distinct("user_id").
			Pluck("user_id", &missingUserIDs).Error; err != nil {
			return err
		}
		for _, id := range missingUserIDs {
			userIDSet[id] = struct{}{}
		}
	}
	if len(userIDSet) == 0 {
		return nil
	}
	missingIDs := make([]string, 0, len(userIDSet))
	for id := range userIDSet {
		missingIDs = append(missingIDs, id)
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var users []model.User
		if err := tx.Select("id, organization_id").Where("id IN ? AND organization_id <> ''", missingIDs).Find(&users).Error; err != nil {
			return err
		}
		for _, user := range users {
			if err := assignLegacyOrganizationData(tx, user.ID, user.OrganizationID); err != nil {
				return err
			}
		}
		return nil
	})
}

func assignLegacyOrganizationData(tx *gorm.DB, userID string, organizationID string) error {
	for _, item := range []any{
		&model.GenerationTask{},
		&model.UserFile{},
		&model.UserProject{},
		&model.UserAsset{},
		&model.UserGenerationRecord{},
		&model.UserProjectVersion{},
	} {
		if err := tx.Model(item).Where("(organization_id = '' OR organization_id IS NULL) AND user_id = ?", userID).Update("organization_id", organizationID).Error; err != nil {
			return err
		}
	}
	return nil
}

func dialector(driver string, dsn string) gorm.Dialector {
	switch driver {
	case "mysql":
		return gormmysql.Open(dsn)
	case "postgres", "postgresql":
		return postgres.Open(dsn)
	default:
		return sqlite.Open(dsn)
	}
}

func isPostgresDriver(driver string) bool {
	return driver == "postgres" || driver == "postgresql"
}

func ensureMySQLDatabase(dsn string) error {
	cfg, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		return err
	}
	target := strings.TrimSpace(cfg.DBName)
	if target == "" {
		return nil
	}
	ctx := context.Background()
	targetDB, err := sql.Open("mysql", dsn)
	if err != nil {
		return err
	}
	err = targetDB.PingContext(ctx)
	_ = targetDB.Close()
	if err == nil {
		return nil
	}
	if !isMySQLError(err, 1049) {
		return err
	}

	maintenance := cfg.Clone()
	maintenance.DBName = ""
	serverDB, err := sql.Open("mysql", maintenance.FormatDSN())
	if err != nil {
		return err
	}
	defer serverDB.Close()

	_, err = serverDB.ExecContext(ctx, "CREATE DATABASE "+quoteMySQLIdentifier(target)+" CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci")
	if isMySQLError(err, 1007) {
		return nil
	}
	return err
}

func ensurePostgresDatabase(dsn string) error {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return err
	}
	target := strings.TrimSpace(cfg.Database)
	if target == "" {
		return nil
	}
	ctx := context.Background()
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err == nil {
		_ = conn.Close(ctx)
		return nil
	}
	if !isPostgresError(err, "3D000") {
		return err
	}

	maintenance := cfg.Copy()
	maintenance.Database = "postgres"
	if strings.EqualFold(target, "postgres") {
		maintenance.Database = "template1"
	}
	conn, err = pgx.ConnectConfig(ctx, maintenance)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	_, err = conn.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{target}.Sanitize(), pgx.QueryExecModeExec)
	if isPostgresError(err, "42P04") {
		return nil
	}
	return err
}

func isMySQLError(err error, number uint16) bool {
	var mysqlErr *mysqldriver.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == number
}

func isPostgresError(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}

func isDuplicateKeyError(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) || isMySQLError(err, 1062) || isPostgresError(err, "23505") {
		return true
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "unique constraint failed") || strings.Contains(message, "constraint failed: unique")
}

func quoteMySQLIdentifier(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}
