package deveco

import (
	"path/filepath"
	"testing"
)

// TestAPIHeadersSessionReuse 验证同一账号的 Session-Id / Chat-Id 跨请求固定。
//
// 这是「Deveco 反代成功一次就停」根因修复的验收点：
// 之前 apiHeaders 每次随机 hexN(16)，上游把每个随机 Session-Id 当成
// 「新开会话」，短时多次请求返回 HTTP 403 UserSessionLimitExceeded
// （"新增会话请求过于频繁"）。固定后同一账号复用同一会话。
func TestAPIHeadersSessionReuse(t *testing.T) {
	dir := t.TempDir()
	m := New(filepath.Join(dir, "accounts.json"))

	acc := &account{ID: "dv-test", Label: "t", JWTToken: "jwt"}
	if err := m.save(&poolFile{Accounts: []*account{acc}}); err != nil {
		t.Fatal(err)
	}

	h1 := m.apiHeaders(acc, "tok-1")
	// 重新从磁盘读（模拟下一个请求，拿到的是持久化后的 ChatID/SessionID）
	loaded, err := m.load()
	if err != nil {
		t.Fatal(err)
	}
	acc2 := loaded.Accounts[0]
	if acc2.ChatID == "" || acc2.SessionID == "" {
		t.Fatal("首次调用后 ChatID/SessionID 应已写回 accounts.json")
	}
	h2 := m.apiHeaders(acc2, "tok-2")

	if got, want := h2.Get("Chat-Id"), h1.Get("Chat-Id"); got != want {
		t.Errorf("Chat-Id 跨请求变了：%q → %q", want, got)
	}
	if got, want := h2.Get("Session-Id"), h1.Get("Session-Id"); got != want {
		t.Errorf("Session-Id 跨请求变了：%q → %q", want, got)
	}
	if len(h1.Get("Session-Id")) > 32 {
		t.Errorf("Session-Id 超 32 字符：%d", len(h1.Get("Session-Id")))
	}
	if h1.Get("Session-Id") == "" || h1.Get("Chat-Id") == "" {
		t.Error("Chat-Id/Session-Id 不能为空")
	}
	// 其它必需头还在（别在改签名时弄丢）
	for _, k := range []string{"Authorization", "User-Agent", "x-deveco-client", "x-deveco-agent", "lang"} {
		if h1.Get(k) == "" {
			t.Errorf("缺请求头 %s", k)
		}
	}
}

// TestAPIHeadersDistinctAccounts 验证不同账号各有各的会话（不能共用）。
func TestAPIHeadersDistinctAccounts(t *testing.T) {
	dir := t.TempDir()
	m := New(filepath.Join(dir, "accounts.json"))
	a1 := &account{ID: "dv-1"}
	a2 := &account{ID: "dv-2"}
	if err := m.save(&poolFile{Accounts: []*account{a1, a2}}); err != nil {
		t.Fatal(err)
	}
	h1 := m.apiHeaders(a1, "t1")
	f, err := m.load()
	if err != nil {
		t.Fatal(err)
	}
	var latestA2 *account
	for _, a := range f.Accounts {
		if a != nil && a.ID == "dv-2" {
			latestA2 = a
		}
	}
	if latestA2 == nil {
		t.Fatal("找不到第二个账号")
	}
	h2 := m.apiHeaders(latestA2, "t2")
	if h1.Get("Session-Id") == h2.Get("Session-Id") {
		t.Errorf("两个账号不该共用 Session-Id：%q", h1.Get("Session-Id"))
	}
}

// TestAPIHeadersNilAccount 验证没有账号对象时不 panic（只生成临时会话头）。
func TestAPIHeadersNilAccount(t *testing.T) {
	dir := t.TempDir()
	m := New(filepath.Join(dir, "accounts.json"))
	h := m.apiHeaders(nil, "tok")
	if h.Get("Session-Id") == "" || h.Get("Chat-Id") == "" {
		t.Error("nil 账号时也应生成会话头")
	}
}
