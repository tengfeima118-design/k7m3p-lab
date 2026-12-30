package deveco

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestAddAccountDedupsByUserID 同一华为账号（userId 相同）重复登录不应生成多条。
//
// 实测 2026-12-30：用 fingerprint(jwtToken) 当 ID，重新登录一次就多一条，
// 结果变成 3 条（1 条旧未实名 + 2 条新已实名），pick() 只取第一条→一直报“未实名”。
func TestAddAccountDedupsByUserID(t *testing.T) {
	dir := t.TempDir()
	m := New(filepath.Join(dir, "accounts.json"))
	m.lastUserID = "u-1001"

	if _, _, err := m.addAccount("jwt-A", "a1", "r1", time.Now(), ""); err != nil {
		t.Fatalf("add A: %v", err)
	}
	m.lastUserID = "u-1001"
	if _, _, err := m.addAccount("jwt-B", "a2", "r2", time.Now(), "true"); err != nil {
		t.Fatalf("add B: %v", err)
	}
	f, err := m.load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(f.Accounts) != 1 {
		t.Fatalf("同一 userId 应只留 1 条，实际 %d 条", len(f.Accounts))
	}
	if f.Accounts[0].UserID != "u-1001" || f.Accounts[0].JWTToken != "jwt-B" {
		t.Errorf("应保留最新凭据: %+v", f.Accounts[0])
	}
}

// TestPickPrefersRealName 账号表里有旧未实名 + 新已实名时，pick 必须选已实名的。
func TestPickPrefersRealName(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "accounts.json")
	f := poolFile{Accounts: []*account{
		{ID: "dvold", JWTToken: "j1", RealName: "false", Label: "false"},
		{ID: "dvnew", JWTToken: "j2", RealName: "true", Label: "true"},
	}}
	buf, _ := json.Marshal(f)
	if err := os.WriteFile(path, buf, 0o600); err != nil {
		t.Fatal(err)
	}
	m := New(path)
	got := m.pick()
	if got == nil {
		t.Fatal("pick 返回 nil")
	}
	if got.ID != "dvnew" {
		t.Errorf("pick 应选已实名账号 dvnew，实际 %s", got.ID)
	}
}
