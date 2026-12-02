package data

import (
	"context"
	"fmt"
	"os"

	"momoko/internal/data/ent/gen"
	"momoko/internal/data/ent/gen/migrate"
	"momoko/internal/data/migration"

	_ "github.com/glebarez/go-sqlite/compat"
	_ "github.com/go-sql-driver/mysql"
	"github.com/google/wire"
	_ "github.com/lib/pq"

	"momoko/internal/conf"
)

// ProviderSet is data providers.
var ProviderSet = wire.NewSet(
	NewData,
	NewAuthRepo,
	NewUserRepo,
	NewSystemRepo,
	NewConfigRepo,
	NewInstanceRepo,
	NewOpenSSHRepo,
	NewNetworkRepo,
	NewTunnelRepo,
	NewUserAPIKeyRepo,
	NewAPIKeyRepo,
	NewFileRepo,
	NewTaskRepo,
	NewOperationLogRepo,
	NewInitializeRepo,
	NewIQCheckRepo,
	NewOIDCRepo,
	NewNodeRepo,
	NewMonitorRepo,
	NewThemeRepo,
	NewGameServerRepo,
	NewGmRepo,
	NewGameOpsRepo,
	NewGameClientLogRepo,
	NewPassportRepo,
	NewAgentRepo,
	NewMcpRepo,
)

// Data is a struct that contains the database client.
type Data struct {
	db *gen.Client
}

// NewData creates a new Data instance.
func NewData(c *conf.Data) (*Data, func(), error) {
	db, err := gen.Open(c.Database.Driver, c.Database.Source)
	if err != nil {
		return nil, nil, err
	}
	if os.Getenv("DEPLOY_ENV") == "dev" {
		// Enable debug mode for detailed logging.
		db = db.Debug()
	}

	// auth 会话模型破坏性变更：旧表结构（token/refresh 双行 + type 枚举）直接丢弃，
	// 不做任何兼容迁移；用户需重新登录。
	if err = dropLegacyAuthTable(context.Background(), db); err != nil {
		return nil, nil, err
	}
	// 应用图标 / 应用背景：自动迁移会删除旧列 game_servers.launcher_*，先改名为 app_*。
	if err = renameAppMediaColumns(context.Background(), db); err != nil {
		return nil, nil, err
	}
	// 用户角色改为多对多：自动迁移会删除旧列 users.user_role，先读出旧对应关系，建表后写回。
	legacyUserRoles := captureLegacyUserRoles(context.Background(), db)
	// 玩家自助的每天次数改为每 N 天次数：自动迁移会删除旧列 daily_limit，先读出来，建表后写回。
	legacySelfServiceLimits := captureLegacySelfServiceLimits(context.Background(), db)
	// 自动迁移：允许删索引/列，直接对齐最新 schema。
	if err = db.Schema.Create(
		context.Background(),
		migrate.WithDropIndex(true),
		migrate.WithDropColumn(true),
	); err != nil {
		return nil, nil, err
	}
	if err = restoreLegacyUserRoles(context.Background(), db, legacyUserRoles); err != nil {
		return nil, nil, err
	}
	if err = restoreLegacySelfServiceLimits(context.Background(), db, legacySelfServiceLimits); err != nil {
		return nil, nil, err
	}
	// 增量 SQL 迁移：按序号执行 internal/data/migration/sql 中上次执行位置之后的新脚本。
	if err = migration.Run(context.Background(), db, c.Database.Driver); err != nil {
		return nil, nil, err
	}
	if err = syncDefaultRBAC(context.Background(), db); err != nil {
		return nil, nil, err
	}
	if err = backfillAPIKeyIDs(context.Background(), db); err != nil {
		return nil, nil, err
	}
	// API Key 改为加密保存：把以前的明文加密（要在补齐 key_id 之后，补的时候要原文）
	if err = encryptLegacyAPIKeys(context.Background(), db); err != nil {
		return nil, nil, err
	}
	cleanup := func() {
		db.Close()
	}
	data := &Data{
		db: db,
	}
	return data, cleanup, nil
}

// dropLegacyAuthTable 强制 DROP 旧 auth 表，避免 type 双行结构残留。
// 破坏性：所有登录会话清空，用户需重新登录。
func dropLegacyAuthTable(ctx context.Context, db *gen.Client) error {
	if _, err := db.ExecContext(ctx, "DROP TABLE IF EXISTS auths"); err != nil {
		return fmt.Errorf("drop legacy auths table: %w", err)
	}
	return nil
}
