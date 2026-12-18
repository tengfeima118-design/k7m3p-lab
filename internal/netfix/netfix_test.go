package netfix

import (
	"os"
	"testing"
)

func TestSetDNSServersOrderAndLoadFile(t *testing.T) {
	SetDNSServers([]string{"/fe80::1%wlan0", "/192.168.1.1"})
	got := dnsCandidates()
	if len(got) < 2 {
		t.Fatalf("candidates=%v", got)
	}
	// 非 link-local 应排前（192.168.1.1），link-local 在后
	if got[0] != "192.168.1.1" {
		t.Fatalf("first=%q want 192.168.1.1; all=%v", got[0], got)
	}
	if got[1] != "fe80::1%wlan0" {
		t.Fatalf("second=%q want fe80::1%%wlan0; all=%v", got[1], got)
	}
	// 尾部仍包含公网备用
	found := false
	for _, s := range got {
		if s == "223.5.5.5" {
			found = true
		}
	}
	if !found {
		t.Fatalf("公网备用丢了: %v", got)
	}
}

func TestLoadDNSServersFromFile(t *testing.T) {
	p := t.TempDir() + "/dns.txt"
	if err := writeTestFile(p, "192.168.1.1\nfe80::1%wlan0\n"); err != nil {
		t.Fatal(err)
	}
	if !LoadDNSServersFromFile(p) {
		t.Fatalf("应读到 DNS")
	}
	if got := dnsCandidates(); got[0] != "192.168.1.1" {
		t.Fatalf("first=%q", got[0])
	}
	if LoadDNSServersFromFile(p + ".missing") {
		t.Fatalf("不存在的文件不应返回 true")
	}
}

func writeTestFile(p, s string) error {
	return os.WriteFile(p, []byte(s), 0o644)
}
