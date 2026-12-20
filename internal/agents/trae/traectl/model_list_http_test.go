package traectl

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestFetchRemoteModelsEndToEnd 用 httptest 假上游验证整条链路：
// 请求路径、query 参数、鉴权/设备头、以及解析后的条目。
//
// 这就是上次靠「装机跑一遍」才能确认的东西，现在本地就能验。
func TestFetchRemoteModelsEndToEnd(t *testing.T) {
	fixture, err := readFixture()
	if err != nil {
		t.Skipf("fixture 缺失（%v），跳过", err)
	}
	var gotPath, gotQuery string
	var gotHeaders http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		gotHeaders = r.Header.Clone()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	// 假凭据：只需 token/设备号非空，上游在本地假服务端不校验。
	_ = srv.URL

	// 注意：fetchRemoteModels 会发 TLS 请求到 https，httptest 是 http。
	// 用 baseOverride 换成 srv.URL 时 http.NewRequest 的 scheme 由 URL 决定，
	// 所以请求会走 http（老测试通道）。
	st := &Store{Product: ProductByKeyOrZero("trae-cn"), baseOverride: srv.URL}
	st.Cred = Credentials{Token: "test-token"}
	st.MachineID = "mid-1"
	st.DeviceID = "did-1"

	entries, err := st.fetchRemoteModels(context.Background())
	if err != nil {
		t.Fatalf("fetchRemoteModels 失败: %v", err)
	}
	if gotPath != "/api/remote/v1/models" {
		t.Errorf("请求路径 = %q，期望 /api/remote/v1/models", gotPath)
	}
	if want := "functions=chat_v3%2Cbuilder_v3%2Cbuilder"; gotQuery != want {
		t.Errorf("query = %q，期望 %q", gotQuery, want)
	}
	for _, h := range []string{"X-App-Id", "x-plugin-channel", "x-ide-version-code",
		"x-ide-token", "Authorization", "User-Agent", "X-Device-Id", "X-Machine-Id", "X-Request-Id"} {
		if gotHeaders.Get(h) == "" {
			t.Errorf("缺请求头 %s", h)
		}
	}
	if gotHeaders.Get("Authorization") != "Cloud-IDE-JWT test-token" {
		t.Errorf("Authorization = %q", gotHeaders.Get("Authorization"))
	}
	if len(entries) != 3 {
		t.Fatalf("期望 3 个模型，得到 %d", len(entries))
	}
}

// TestFetchModelListFallsBackToRemote 验证 FetchModelList 会优先走 remote 主路径。
func TestFetchModelListFallsBackToRemote(t *testing.T) {
	fixture, err := readFixture()
	if err != nil {
		t.Skipf("fixture 缺失（%v），跳过", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	st := &Store{Product: ProductByKeyOrZero("trae-cn"), baseOverride: srv.URL}
	st.Cred = Credentials{Token: "t"}
	st.MachineID, st.DeviceID = "m", "d"

	entries, err := st.FetchModelList(context.Background())
	if err != nil {
		t.Fatalf("FetchModelList 失败: %v", err)
	}
	if modelListSource != "remote/v1/models" {
		t.Fatalf("来源应为 remote/v1/models，实际 %q", modelListSource)
	}
	if len(entries) != 3 {
		t.Fatalf("期望 3 个，得到 %d", len(entries))
	}
	if modelListLegacyNote != "" {
		t.Errorf("走主路径时不该有 legacy note：%q", modelListLegacyNote)
	}
}
