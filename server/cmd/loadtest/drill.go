package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	dbdriver "github.com/go-sql-driver/mysql"
	p "livegame/internal/platform"
	"livegame/internal/storage"
	"livegame/internal/wuxing"
	"livegame/migrations"
)

// drill 在独立测试实例上新建两个临时库，演练迁移、回滚和备份恢复。
func drill(cfg storage.Config, bin string) error {
	ctx := context.Background()
	c := dbdriver.NewConfig()
	c.User, c.Passwd, c.Net, c.Addr = cfg.MySQLUser, cfg.MySQLPassword, "tcp", cfg.MySQLAddr
	root, err := sql.Open("mysql", c.FormatDSN())
	if err != nil {
		return err
	}
	defer root.Close()
	stamp := time.Now().UnixNano() % 1e9
	src, dst := fmt.Sprintf("lg_drill_test_%d", stamp), fmt.Sprintf("lg_restore_test_%d", stamp)
	for _, n := range []string{src, dst} {
		if _, err := root.Exec("CREATE DATABASE " + n + " CHARACTER SET utf8mb4"); err != nil {
			return err
		}
		defer root.Exec("DROP DATABASE " + n)
	}
	open := func(n string) (*storage.Store, error) {
		cc := cfg
		cc.MySQLDB = n
		return storage.Open(cc)
	}
	a, err := open(src)
	if err != nil {
		return err
	}
	defer a.Close()

	applied, err := a.Upgrade(ctx)
	if err != nil {
		return err
	}
	fmt.Println("迁移完成", applied)
	all, _ := migrations.All()
	if len(all) > 1 && a.Rollback(ctx, all[0].Version) == nil {
		return errors.New("非最近版本被回滚")
	}
	for i := len(all) - 1; i >= 0; i-- {
		if err := a.Rollback(ctx, all[i].Version); err != nil {
			return err
		}
		fmt.Println("回滚完成", all[i].Version)
	}
	if todo, err := a.Pending(ctx); err != nil || len(todo) != len(all) {
		return fmt.Errorf("回滚后待迁移项异常 %v %v", todo, err)
	}
	if _, err := a.Upgrade(ctx); err != nil {
		return err
	}
	fmt.Println("重新迁移完成")

	key := "arena/wuxing/drill"
	start := p.Command{ID: "drill-start", Kind: "start", Rounds: 6, Boost: 10}
	if _, _, err := a.Apply(ctx, key, 0, start, wuxing.Step); err != nil {
		return err
	}
	join := p.Command{ID: "drill-join", Kind: "comment", Match: start.ID, Round: 1, UID: "u1", Name: "观众", Text: "红"}
	before, _, err := a.Apply(ctx, key, 0, join, wuxing.Step)
	if err != nil {
		return err
	}

	dir, err := os.MkdirTemp("", "lg-drill-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	host, port, _ := strings.Cut(cfg.MySQLAddr, ":")
	conn := []string{"--no-defaults", "--protocol=TCP", "--ssl-mode=DISABLED", "-h" + host, "-P" + port, "-u" + cfg.MySQLUser}
	run := func(name string, in []byte, args ...string) ([]byte, error) {
		cmd := exec.Command(filepath.Join(bin, name), append(append([]string{}, conn...), args...)...)
		cmd.Env = append(os.Environ(), "MYSQL_PWD="+cfg.MySQLPassword)
		cmd.Stdin = bytes.NewReader(in)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("%s: %v %s", name, err, stderr.String())
		}
		return out, nil
	}
	t := time.Now()
	dump, err := run("mysqldump", nil, "--single-transaction", "--no-tablespaces", "--set-gtid-purged=OFF", "--default-character-set=utf8mb4", src)
	if err != nil {
		return err
	}
	file := filepath.Join(dir, "backup.sql")
	if err := os.WriteFile(file, dump, 0o600); err != nil {
		return err
	}
	fmt.Printf("备份完成 %d 字节，耗时 %s\n", len(dump), time.Since(t).Round(time.Millisecond))
	t = time.Now()
	if _, err := run("mysql", dump, "--default-character-set=utf8mb4", dst); err != nil {
		return err
	}
	fmt.Printf("恢复完成，耗时 %s\n", time.Since(t).Round(time.Millisecond))

	b, err := open(dst)
	if err != nil {
		return err
	}
	defer b.Close()
	if todo, err := b.Pending(ctx); err != nil || len(todo) != 0 {
		return fmt.Errorf("恢复库结构不完整 %v %v", todo, err)
	}
	after, err := b.Get(ctx, key)
	if err != nil || after.Version != before.Version || !bytes.Equal(after.State, before.State) {
		return fmt.Errorf("恢复后快照不一致 %v", err)
	}
	if _, dup, err := b.Apply(ctx, key, 0, join, wuxing.Step); err != nil || !dup {
		return fmt.Errorf("恢复后幂等记录丢失 %v", err)
	}
	fmt.Println("恢复校验通过：迁移版本、房间快照和幂等记录一致")
	return nil
}
