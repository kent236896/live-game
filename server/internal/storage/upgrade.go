package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"livegame/migrations"
)

type schemaDB interface {
	applied(ctx context.Context) (map[string]bool, error)
	hasTable(ctx context.Context, name string) (bool, error)
	exec(ctx context.Context, stmt string) error
}

type mysqlSchema struct{ conn *sql.Conn }

func (m mysqlSchema) hasTable(ctx context.Context, name string) (bool, error) {
	var n int
	err := m.conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = ?", name).Scan(&n)
	return n > 0, err
}

func (m mysqlSchema) applied(ctx context.Context) (map[string]bool, error) {
	out := map[string]bool{}
	ok, err := m.hasTable(ctx, "lg_schema_migrations")
	if err != nil || !ok {
		return out, err
	}
	rows, err := m.conn.QueryContext(ctx, "SELECT version FROM lg_schema_migrations")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out[v] = true
	}
	return out, rows.Err()
}

func (m mysqlSchema) exec(ctx context.Context, stmt string) error {
	_, err := m.conn.ExecContext(ctx, stmt)
	return err
}

func pending(ctx context.Context, db schemaDB, all []migrations.Migration) ([]migrations.Migration, error) {
	done, err := db.applied(ctx)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, m := range all {
		known[m.Version] = true
	}
	for v := range done {
		if !known[v] {
			return nil, fmt.Errorf("数据库中存在当前程序不认识的迁移版本 %s", v)
		}
	}
	var out []migrations.Migration
	for _, m := range all {
		if done[m.Version] {
			if len(out) > 0 {
				return nil, fmt.Errorf("迁移顺序异常：%s 已执行但 %s 未执行", m.Version, out[0].Version)
			}
			continue
		}
		for _, t := range m.Tables {
			ok, err := db.hasTable(ctx, t)
			if err != nil {
				return nil, err
			}
			if ok {
				return nil, fmt.Errorf("迁移 %s 未完成：表 %s 已存在，请人工核对后再试", m.Version, t)
			}
		}
		out = append(out, m)
	}
	return out, nil
}

func upgrade(ctx context.Context, db schemaDB, all []migrations.Migration) ([]string, error) {
	todo, err := pending(ctx, db, all)
	if err != nil {
		return nil, err
	}
	var applied []string
	for _, m := range todo {
		for i, stmt := range m.Statements {
			if err := db.exec(ctx, stmt); err != nil {
				return applied, fmt.Errorf("迁移 %s 第 %d 条语句失败：%w", m.Version, i+1, err)
			}
		}
		applied = append(applied, m.Version)
	}
	return applied, nil
}

func (s *Store) withSchema(ctx context.Context, fn func(schemaDB) error) error {
	if s.db == nil {
		return errors.New("需要 MySQL 存储")
	}
	pool, err := s.db.DB()
	if err != nil {
		return err
	}
	conn, err := pool.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var got sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(CONCAT('lg_migrate_', MD5(DATABASE())), 3)").Scan(&got); err != nil {
		return err
	}
	if got.Int64 != 1 {
		return errors.New("另一个进程正在更新数据库")
	}
	defer conn.ExecContext(context.Background(), "DO RELEASE_LOCK(CONCAT('lg_migrate_', MD5(DATABASE())))")
	return fn(mysqlSchema{conn})
}

// Upgrade 创建缺失的基础表，并按顺序执行尚未应用的版本化迁移。
func (s *Store) Upgrade(ctx context.Context) ([]string, error) {
	all, err := migrations.All()
	if err != nil {
		return nil, err
	}
	var applied []string
	err = s.withSchema(ctx, func(db schemaDB) error {
		if _, err := pending(ctx, db, all); err != nil {
			return err
		}
		if err := s.Migrate(); err != nil {
			return err
		}
		applied, err = upgrade(ctx, db, all)
		return err
	})
	return applied, err
}

func rollback(ctx context.Context, db schemaDB, all []migrations.Migration, version string) error {
	done, err := db.applied(ctx)
	if err != nil {
		return err
	}
	latest := ""
	for _, m := range all {
		if done[m.Version] {
			latest = m.Version
		}
	}
	if latest == "" || latest != version {
		return fmt.Errorf("只能回滚最近一次迁移，当前为 %q", latest)
	}
	stmts, err := migrations.Down(version)
	if err != nil {
		return err
	}
	for i, stmt := range stmts {
		if err := db.exec(ctx, stmt); err != nil {
			return fmt.Errorf("回滚 %s 第 %d 条语句失败：%w", version, i+1, err)
		}
	}
	return nil
}

// Rollback 回滚最近一次迁移，调用方必须先完成备份。
func (s *Store) Rollback(ctx context.Context, version string) error {
	all, err := migrations.All()
	if err != nil {
		return err
	}
	return s.withSchema(ctx, func(db schemaDB) error { return rollback(ctx, db, all, version) })
}

// Pending 只读列出尚未执行的迁移。
func (s *Store) Pending(ctx context.Context) ([]string, error) {
	if s.db == nil {
		return nil, errors.New("需要 MySQL 存储")
	}
	all, err := migrations.All()
	if err != nil {
		return nil, err
	}
	pool, err := s.db.DB()
	if err != nil {
		return nil, err
	}
	conn, err := pool.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	db := mysqlSchema{conn}
	var out []string
	for _, t := range []string{"lg_rooms", "lg_events"} {
		ok, err := db.hasTable(ctx, t)
		if err != nil {
			return nil, err
		}
		if !ok {
			out = append(out, t)
		}
	}
	todo, err := pending(ctx, db, all)
	if err != nil {
		return nil, err
	}
	for _, m := range todo {
		out = append(out, m.Version)
	}
	return out, nil
}

// AutoMigrateEnabled 由启动参数或 DB_AUTO_MIGRATE 决定，DB_AUTO_MIGRATE=0 可关闭。
func AutoMigrateEnabled(flagOn bool) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("DB_AUTO_MIGRATE"))) {
	case "1", "true", "on":
		return true
	case "0", "false", "off":
		return false
	}
	return flagOn
}

func (s *Store) UpgradeAndLog(ctx context.Context) error {
	applied, err := s.Upgrade(ctx)
	for _, v := range applied {
		log.Println("已应用迁移", v)
	}
	if err != nil {
		return fmt.Errorf("数据库更新失败：%w", err)
	}
	if len(applied) == 0 {
		log.Println("数据库结构已是最新")
	}
	return nil
}
