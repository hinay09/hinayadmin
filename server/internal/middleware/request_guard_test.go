package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"
)

func TestInspectRequest(t *testing.T) {
	cfg := requestGuardConfig{
		enabled:            true,
		maxURLBytes:        1024,
		maxBodyBytes:       1024,
		maxUploadBodyBytes: 2048,
	}
	tests := []struct {
		name        string
		method      string
		target      string
		contentType string
		bodyLength  int64
		rawQuery    string
		wantStatus  int
		wantReason  string
	}{
		{name: "正常GET", method: http.MethodGet, target: "/api/v1/system/users?page=1&keyword=张三"},
		{name: "普通SQL单词", method: http.MethodGet, target: "/api/v1/cms/articles?keyword=select"},
		{name: "普通富文本查询", method: http.MethodGet, target: "/api/v1/cms/articles?keyword=%3Cp%3Ehello%3C%2Fp%3E"},
		{name: "正常JSON", method: http.MethodPost, target: "/api/v1/auth/login", contentType: "application/json", bodyLength: 1024},
		{name: "正常上传", method: http.MethodPost, target: "/api/v1/system/files/upload", contentType: "multipart/form-data; boundary=abc", bodyLength: 2048},
		{name: "危险方法", method: http.MethodTrace, target: "/api/v1/auth/login", wantStatus: http.StatusMethodNotAllowed, wantReason: "method_not_allowed"},
		{name: "路径穿越", method: http.MethodGet, target: "/api/v1/system/../../etc/passwd", wantStatus: http.StatusForbidden, wantReason: "path_traversal"},
		{name: "双重编码路径穿越", method: http.MethodGet, target: "/api/v1/system/%252e%252e/%252e%252e/etc/passwd", wantStatus: http.StatusForbidden, wantReason: "path_traversal"},
		{name: "反斜杠路径", method: http.MethodGet, target: "/api/v1/system/%5c..%5cetc/passwd", wantStatus: http.StatusForbidden, wantReason: "backslash_in_path"},
		{name: "空字节", method: http.MethodGet, target: "/api/v1/system/users%2500.json", wantStatus: http.StatusBadRequest, wantReason: "control_character_in_path"},
		{name: "联合查询注入", method: http.MethodGet, target: "/api/v1/system/users?keyword=%27%20UNION%20SELECT%20password%20FROM%20sys_user--", wantStatus: http.StatusForbidden, wantReason: "malicious_query_payload"},
		{name: "布尔注入", method: http.MethodGet, target: "/api/v1/system/users?id=1%20OR%201=1", wantStatus: http.StatusForbidden, wantReason: "malicious_query_payload"},
		{name: "脚本注入", method: http.MethodGet, target: "/api/v1/cms/articles?keyword=%3Cscript%3Ealert(1)%3C%2Fscript%3E", wantStatus: http.StatusForbidden, wantReason: "malicious_query_payload"},
		{name: "双重编码脚本", method: http.MethodGet, target: "/api/v1/cms/articles?keyword=%253Cscript%253Ealert(1)%253C%252Fscript%253E", wantStatus: http.StatusForbidden, wantReason: "malicious_query_payload"},
		{name: "URL超长", method: http.MethodGet, target: "/api/v1/system/users?keyword=" + strings.Repeat("a", 1025), wantStatus: http.StatusRequestURITooLong, wantReason: "url_too_long"},
		{name: "JSON过大", method: http.MethodPost, target: "/api/v1/auth/login", contentType: "application/json", bodyLength: 1025, wantStatus: http.StatusRequestEntityTooLarge, wantReason: "body_too_large"},
		{name: "上传过大", method: http.MethodPost, target: "/api/v1/system/files/upload", contentType: "multipart/form-data; boundary=abc", bodyLength: 2049, wantStatus: http.StatusRequestEntityTooLarge, wantReason: "body_too_large"},
		{name: "错误编码", method: http.MethodGet, target: "/api/v1/system/users?keyword=x", rawQuery: "keyword=%zz", wantStatus: http.StatusBadRequest, wantReason: "invalid_query_encoding"},
		{name: "错误ContentType", method: http.MethodPost, target: "/api/v1/auth/login", contentType: "application/json; charset", wantStatus: http.StatusBadRequest, wantReason: "invalid_content_type"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(tt.method, tt.target, nil)
			if tt.rawQuery != "" {
				r.URL.RawQuery = tt.rawQuery
			}
			r.ContentLength = tt.bodyLength
			if tt.contentType != "" {
				r.Header.Set("Content-Type", tt.contentType)
			}
			got := inspectRequest(r, cfg)
			if tt.wantStatus == 0 {
				if got != nil {
					t.Fatalf("inspectRequest() rejected request: %+v", got)
				}
				return
			}
			if got == nil || got.status != tt.wantStatus || got.reason != tt.wantReason {
				t.Fatalf("inspectRequest() = %+v, want status=%d reason=%s", got, tt.wantStatus, tt.wantReason)
			}
		})
	}
}

func TestDecodeRequestValuePreservesLiteralPercent(t *testing.T) {
	got, err := decodeRequestValue("100%25")
	if err != nil || got != "100%" {
		t.Fatalf("decodeRequestValue() = %q, %v; want 100%%, nil", got, err)
	}
}

func TestRequestGuardHTTP(t *testing.T) {
	s := g.Server(guid.S())
	s.SetAddr("127.0.0.1:0")
	s.SetDumpRouterMap(false)
	s.Group("/api/v1", func(group *ghttp.RouterGroup) {
		group.Middleware(RequestId, SecurityHeaders, RequestGuard)
		handler := func(r *ghttp.Request) {
			r.Response.WriteJson(g.Map{"code": 0, "message": "ok"})
		}
		group.ALL("/ping", handler)
		group.ALL("/ping/*path", handler)
	})
	if err := s.Start(); err != nil {
		t.Fatalf("start test server: %v", err)
	}
	defer func() {
		if err := s.Shutdown(); err != nil {
			t.Errorf("shutdown test server: %v", err)
		}
	}()
	time.Sleep(100 * time.Millisecond)

	baseURL := fmt.Sprintf("http://127.0.0.1:%d/api/v1/ping", s.GetListenedPort())
	tests := []struct {
		name       string
		method     string
		target     string
		wantStatus int
	}{
		{name: "正常请求", method: http.MethodGet, target: baseURL + "?keyword=select", wantStatus: http.StatusOK},
		{name: "SQL注入", method: http.MethodGet, target: baseURL + "?id=1%20OR%201=1", wantStatus: http.StatusForbidden},
		{name: "双重编码路径穿越", method: http.MethodGet, target: baseURL + "/%252e%252e/%252e%252e/etc", wantStatus: http.StatusForbidden},
		{name: "危险方法", method: http.MethodTrace, target: baseURL, wantStatus: http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest(tt.method, tt.target, nil)
			if err != nil {
				t.Fatalf("new request: %v", err)
			}
			req.Header.Set("X-Request-Id", "bad request id")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("do request: %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tt.wantStatus)
			}
			if got := resp.Header.Get("X-Request-Id"); got == "" || strings.ContainsAny(got, " \r\n") {
				t.Fatalf("unsafe request id in response: %q", got)
			}
			if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
				t.Fatalf("X-Content-Type-Options = %q", got)
			}
			if got := resp.Header.Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q", got)
			}
		})
	}
}
