package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadMigrationsRequiresDownFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "0001_test.sql"), []byte("SELECT 1"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadMigrations(dir); err == nil {
		t.Fatal("expected missing down migration error")
	}
}

func TestLoadMigrationsSortsVersions(t *testing.T) {
	dir := t.TempDir()
	for _, version := range []string{"0002_second", "0001_first"} {
		if err := os.WriteFile(filepath.Join(dir, version+".sql"), []byte("SELECT 1"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, version+".down.sql"), []byte("SELECT 1"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	migrations, err := loadMigrations(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(migrations) != 2 || migrations[0].version != 1 || migrations[1].version != 2 {
		t.Fatalf("unexpected migration order: %+v", migrations)
	}
}

// 真实迁移目录必须能整体加载：加载器要求每个 up 迁移都有配对的 .down.sql，
// 一旦遗漏（例如 0057 曾缺少 down 文件），migrate up 会直接报错、所有迁移都无法执行。
func TestRealMigrationsAreLoadable(t *testing.T) {
	root := filepath.Join("..", "..", "..", "migrations")
	migrations, err := loadMigrations(root)
	if err != nil {
		t.Fatalf("load migrations from %s: %v", root, err)
	}
	if len(migrations) == 0 {
		t.Fatal("expected migrations to be found")
	}
}

// 随部署产物发布的 deploy/rpicx/migrations 必须与仓库 migrations 完全一致。
// DEPLOYMENT.md 要求运维从该目录执行迁移（MIGRATIONS_DIR=/opt/rpicx/migrations），
// 它一旦落后于仓库（历史上曾缺 15 个版本），部署出来的库就会缺少新代码正在读写的表/列。
//
// deploy/ 是 .gitignore 的打包目录：全新克隆里不存在，此时跳过；一旦存在（打包/部署机上）
// 就必须逐字节一致，否则本测试失败，阻止带旧迁移的产物被发出去。
func TestDeployMigrationsMatchRepository(t *testing.T) {
	repo := filepath.Join("..", "..", "..", "migrations")
	deploy := filepath.Join("..", "..", "..", "deploy", "rpicx", "migrations")

	if _, err := os.Stat(deploy); errors.Is(err, os.ErrNotExist) {
		t.Skip("deploy/rpicx/migrations 不存在（全新克隆或未打包），跳过一致性检查")
	}

	repoFiles := migrationFileContents(t, repo)
	deployFiles := migrationFileContents(t, deploy)

	for name, sum := range repoFiles {
		got, ok := deployFiles[name]
		if !ok {
			t.Errorf("deploy 缺迁移文件: %s", name)
			continue
		}
		if got != sum {
			t.Errorf("迁移文件内容不一致: %s", name)
		}
	}
	for name := range deployFiles {
		if _, ok := repoFiles[name]; !ok {
			t.Errorf("deploy 存在仓库没有的迁移文件: %s", name)
		}
	}
}

func migrationFileContents(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	out := make(map[string]string, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		out[entry.Name()] = fmt.Sprintf("%x", sha256.Sum256(data))
	}
	return out
}
