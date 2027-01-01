package cmd

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/settings"
)

// Production never runs Sync2 over an installed database. New schema versions
// must supply an explicit migration before this check can accept them.
func openFinanceDatabase(c *core.CliContext, config *settings.Config) error {
	db := config.DatabaseConfig
	if db.DatabaseType != settings.MySqlDbType || !validFinanceDB(db.DatabaseName, db.DatabaseUser) || len(db.DatabasePassword) < 20 || len(config.SecretKey) < 32 ||
		config.AutoUpdateDatabase || !config.EnableUserRegister {
		return errors.New("Family Finance 配置不完整，请核对专用账号、密钥文件和正式版配置")
	}
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(config.SecretKey)))
	storage, err := os.ReadFile("storage/instance")
	if err != nil || string(storage) != key {
		return errors.New("附件目录缺失或密钥不匹配，请检查原 storage 目录")
	}
	const file = "data/installed"
	marker, err := os.ReadFile(file)
	fresh := os.IsNotExist(err)
	if !fresh && (err != nil || string(marker) != key) {
		return errors.New("安装标记与密钥不匹配，请检查原项目的挂载目录")
	}
	cfg := mysql.NewConfig()
	cfg.Net, cfg.Addr, cfg.User, cfg.Passwd, cfg.Timeout = "tcp", db.DatabaseHost, db.DatabaseUser, db.DatabasePassword, 10*time.Second
	pool, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx := context.Background()
	conn, err := pool.Conn(ctx)
	if err != nil {
		return fmt.Errorf("无法连接专用 MariaDB 账号，请检查主机、端口和授权: %w", err)
	}
	defer conn.Close()
	var locked int
	if err = conn.QueryRowContext(ctx, "SELECT GET_LOCK('family_finance.init', 10)").Scan(&locked); err != nil || locked != 1 {
		return errors.New("无法取得初始化锁，请检查是否已启动另一个实例")
	}
	// The dedicated connection (and its lock) is closed on return.
	exec := func(query string, args ...any) error { _, err := conn.ExecContext(ctx, query, args...); return err }
	var setupHash []byte
	if fresh {
		setupHash, err = os.ReadFile("data/initialize")
		if err != nil || len(setupHash) != 64 {
			return errors.New("缺少安装标记，请检查原 data 目录")
		}
		if err = exec("CREATE DATABASE IF NOT EXISTS `" + db.DatabaseName + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
			return err
		}
	}
	if err = exec("USE `" + db.DatabaseName + "`"); err != nil {
		return fmt.Errorf("原数据库不可用，停止启动以保护账本: %w", err)
	}
	var count, bad int
	const tables = "SELECT COUNT(*), COALESCE(SUM(engine <> 'InnoDB' OR engine IS NULL),0) FROM information_schema.tables WHERE table_schema=DATABASE()"
	if err = conn.QueryRowContext(ctx, tables).Scan(&count, &bad); err != nil {
		return err
	}
	if fresh && count == 0 {
		if err = exec("CREATE TABLE finance_install (id TINYINT PRIMARY KEY, instance CHAR(64) NOT NULL, version INT NOT NULL, tables_count INT NOT NULL, setup_hash CHAR(64) NOT NULL, founder BIGINT NOT NULL) ENGINE=InnoDB"); err != nil {
			return err
		}
		if err = exec("INSERT INTO finance_install VALUES (1,?,0,0,?,0)", key, string(setupHash)); err != nil {
			return err
		}
	}
	var instance string
	var version, expected int
	err = conn.QueryRowContext(ctx, "SELECT instance, version, tables_count FROM finance_install WHERE id=1").Scan(&instance, &version, &expected)
	if err != nil || key != instance || bad != 0 {
		return errors.New("数据库已有其他表、安装标记不匹配或引擎不是 InnoDB，停止启动")
	}
	if version == 0 {
		if err = updateAllDatabaseTablesStructure(c); err != nil {
			return err
		}
		if err = conn.QueryRowContext(ctx, tables).Scan(&count, &bad); err != nil {
			return err
		}
		if bad != 0 {
			return errors.New("请使用 InnoDB 事务表")
		}
		if fresh {
			if err = os.WriteFile(file, []byte(key), 0600); err != nil {
				return err
			}
			if err = os.Remove("data/initialize"); err != nil {
				return err
			}
		}
		return exec("UPDATE finance_install SET version=2,tables_count=? WHERE id=1 AND version=0", count)
	}
	if version == 1 {
		return errors.New("检测到旧版数据库，请在备份和恢复验证后离线升级。未自动修改账本")
	}
	if fresh || version != 2 || count != expected {
		return errors.New("数据库版本、表数量或持久目录不匹配。请核对原挂载及备份，未重新初始化")
	}
	// Never alter an existing ledger on startup.
	var ready int
	if err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='family_member' AND column_name='real_name' AND data_type='varchar' AND character_maximum_length=32 AND is_nullable='NO'").Scan(&ready); err != nil {
		return err
	}
	if ready != 1 {
		return errors.New("缺少正确的成员真实姓名字段，请先备份并完成成员姓名升级")
	}
	if err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=DATABASE() AND ((table_name='family_stock' AND column_name='assignment' AND data_type='text') OR (table_name='family_ticket' AND column_name='favorite' AND data_type IN ('tinyint','bit','int')))").Scan(&ready); err != nil {
		return err
	}
	if ready != 2 {
		return errors.New("请先备份并完成物品与 AA 名单字段升级")
	}
	return nil
}
