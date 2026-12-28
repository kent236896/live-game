// Package migrations 内嵌版本化迁移脚本。回滚脚本只能由显式命令执行。
package migrations

import (
	"embed"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

//go:embed *.up.sql
var files embed.FS

type Migration struct {
	Version    string
	Statements []string
	Tables     []string
}

var createTable = regexp.MustCompile(`(?i)^CREATE\s+TABLE\s+([A-Za-z0-9_]+)`)

func All() ([]Migration, error) {
	entries, err := files.ReadDir(".")
	if err != nil {
		return nil, err
	}
	var out []Migration
	for _, e := range entries {
		raw, err := files.ReadFile(e.Name())
		if err != nil {
			return nil, err
		}
		m, err := Parse(strings.TrimSuffix(e.Name(), ".up.sql"), string(raw))
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}

//go:embed *.down.sql
var downs embed.FS

// Down 返回指定版本的回滚语句。
func Down(version string) ([]string, error) {
	raw, err := downs.ReadFile(version + ".down.sql")
	if err != nil {
		return nil, fmt.Errorf("迁移 %s 缺少回滚脚本", version)
	}
	out := split(string(raw))
	if len(out) == 0 {
		return nil, fmt.Errorf("迁移 %s 的回滚脚本为空", version)
	}
	return out, nil
}

func split(sql string) []string {
	var body strings.Builder
	for _, line := range strings.Split(sql, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		body.WriteString(line)
		body.WriteByte('\n')
	}
	var out []string
	for _, part := range strings.Split(body.String(), ";") {
		if stmt := strings.TrimSpace(part); stmt != "" {
			out = append(out, stmt)
		}
	}
	return out
}

func Parse(version, sql string) (Migration, error) {
	m := Migration{Version: version}
	for _, stmt := range split(sql) {
		m.Statements = append(m.Statements, stmt)
		if t := createTable.FindStringSubmatch(stmt); t != nil {
			m.Tables = append(m.Tables, t[1])
		}
	}
	if len(m.Statements) == 0 {
		return m, fmt.Errorf("迁移 %s 为空", version)
	}
	last := m.Statements[len(m.Statements)-1]
	if !strings.HasPrefix(strings.ToUpper(last), "INSERT INTO LG_SCHEMA_MIGRATIONS") || !strings.Contains(last, "'"+version+"'") {
		return m, fmt.Errorf("迁移 %s 必须以记录自身版本的语句结束", version)
	}
	return m, nil
}
