package core

import (
	"strings"
	"testing"
)

func TestDKeyCreateVerifyToggleDelete(t *testing.T) {
	d := t.TempDir()
	st := &DKeyStore{byID: map[string]*DKey{}, bySm: map[string]*DKey{}}
	st.SetDKeysPath(d + "/dkeys.json")
	k, secret, err := st.Create("t1", true, 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(secret, "sk-dk-") {
		t.Fatalf("secret=%q", secret)
	}
	if k.Digest == "" || k.Digest == secret {
		t.Fatalf("digest 应存摘要而非明文: %q", k.Digest)
	}
	if st.Verify(secret) == nil {
		t.Fatalf("verify 未命中")
	}
	if st.Verify("sk-dk-wrong") != nil {
		t.Fatalf("错误 key 不应命中")
	}
	if !st.SetEnabled(k.ID, false) || st.Verify(secret) != nil {
		t.Fatalf("停用后不应通过")
	}
	st.SetEnabled(k.ID, true)
	if !st.Delete(k.ID) || st.Verify(secret) != nil {
		t.Fatalf("删除后不应通过")
	}
	// List 不含明文
	st.Create("t2", false, 100, 0, 0)
	for _, x := range st.List() {
		if x.Secret != "" {
			t.Fatalf("List 不应带明文")
		}
	}
}

func TestDKeyPersistsAcrossReload(t *testing.T) {
	d := t.TempDir()
	st := &DKeyStore{byID: map[string]*DKey{}, bySm: map[string]*DKey{}}
	st.SetDKeysPath(d + "/dkeys.json")
	_, secret, _ := st.Create("persist", true, 0, 0, 0)
	st2 := &DKeyStore{byID: map[string]*DKey{}, bySm: map[string]*DKey{}}
	st2.SetDKeysPath(d + "/dkeys.json")
	if st2.Verify(secret) == nil {
		t.Fatalf("重启后下游 Key 应仍可用")
	}
}

func TestVerifyDKeyOrAdmin(t *testing.T) {
	d := t.TempDir()
	DKeys.SetDKeysPath(d + "/dkeys.json")
	_, secret, _ := DKeys.Create("t", true, 0, 0, 0)
	if !VerifyDKeyOrAdmin("adm", "adm") {
		t.Fatalf("admin key 应通过")
	}
	if !VerifyDKeyOrAdmin("adm", secret) {
		t.Fatalf("下游 key 应通过")
	}
	if VerifyDKeyOrAdmin("adm", "bad") {
		t.Fatalf("错误 key 不应通过")
	}
}
