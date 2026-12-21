package middleware

import (
	"context"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"hinay.cn/admin/utility/ipx"
	"hinay.cn/admin/utility/xerror"
)

const (
	defaultMaxURLBytes          = int64(8192)
	defaultMaxBodyBytes         = int64(2 << 20)
	defaultMaxUploadBodyBytes   = int64(22 << 20)
	maxRequestGuardDecodeRounds = 4
)

type requestGuardConfig struct {
	enabled            bool
	maxURLBytes        int64
	maxBodyBytes       int64
	maxUploadBodyBytes int64
}

type requestRejection struct {
	status  int
	reason  string
	message string
}

var (
	requestGuardOnce sync.Once
	requestGuardCfg  requestGuardConfig

	allowedRequestMethods = map[string]struct{}{
		http.MethodGet:     {},
		http.MethodHead:    {},
		http.MethodPost:    {},
		http.MethodPut:     {},
		http.MethodPatch:   {},
		http.MethodDelete:  {},
		http.MethodOptions: {},
	}

	queryAttackPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\bunion\s+(?:all\s+)?select\b`),
		regexp.MustCompile(`(?i)\b(?:or|and)\s+(?:\d+|'[^']*'|"[^"]*")\s*=\s*(?:\d+|'[^']*'|"[^"]*")`),
		regexp.MustCompile(`(?i);\s*(?:drop|alter|delete|update|insert|truncate)\b`),
		regexp.MustCompile(`(?i)\b(?:benchmark|sleep|load_file)\s*\(`),
		regexp.MustCompile(`(?i)\binformation_schema\b`),
		regexp.MustCompile(`(?i)<\s*/?\s*(?:script|iframe|object|embed|svg|math)\b`),
		regexp.MustCompile(`(?i)\bjavascript\s*:`),
		regexp.MustCompile(`(?i)\bon(?:error|load|click|mouseover|focus)\s*=`),
		regexp.MustCompile(`(?i)\$\{\s*jndi\s*:`),
	}
)

func loadRequestGuardConfig(ctx context.Context) requestGuardConfig {
	requestGuardOnce.Do(func() {
		requestGuardCfg = requestGuardConfig{
			enabled:            true,
			maxURLBytes:        defaultMaxURLBytes,
			maxBodyBytes:       defaultMaxBodyBytes,
			maxUploadBodyBytes: defaultMaxUploadBodyBytes,
		}
		if v, err := g.Cfg().Get(ctx, "securityGuard.enable", true); err == nil {
			requestGuardCfg.enabled = v.Bool()
		}
		if v, err := g.Cfg().Get(ctx, "securityGuard.maxUrlBytes", defaultMaxURLBytes); err == nil && v.Int64() > 0 {
			requestGuardCfg.maxURLBytes = v.Int64()
		}
		if v, err := g.Cfg().Get(ctx, "securityGuard.maxBodyBytes", defaultMaxBodyBytes); err == nil && v.Int64() > 0 {
			requestGuardCfg.maxBodyBytes = v.Int64()
		}
		if v, err := g.Cfg().Get(ctx, "securityGuard.uploadMaxBodyBytes", defaultMaxUploadBodyBytes); err == nil && v.Int64() > 0 {
			requestGuardCfg.maxUploadBodyBytes = v.Int64()
		}
	})
	return requestGuardCfg
}

// RequestGuard 在鉴权与请求体审计之前拦截畸形请求和常见攻击载荷。
// 查询串只匹配高置信度特征；正文不扫描 SQL/XSS，避免误伤富文本与代码内容。
func RequestGuard(r *ghttp.Request) {
	cfg := loadRequestGuardConfig(r.Context())
	if !cfg.enabled {
		r.Middleware.Next()
		return
	}
	if rejection := inspectRequest(r.Request, cfg); rejection != nil {
		g.Log().Warningf(r.Context(), "request guarded: ip=%s method=%s path=%q reason=%s",
			ipx.FromRequest(r.Context(), r), r.Method, r.URL.Path, rejection.reason)
		r.Response.WriteStatus(rejection.status, g.Map{
			"code":    xerror.CodeParamInvalid.Code(),
			"message": rejection.message,
			"data":    nil,
		})
		r.ExitAll()
		return
	}
	r.Middleware.Next()
}

func inspectRequest(r *http.Request, cfg requestGuardConfig) *requestRejection {
	if _, ok := allowedRequestMethods[r.Method]; !ok {
		return rejectRequest(http.StatusMethodNotAllowed, "method_not_allowed", "请求方法不允许")
	}
	requestURI := r.RequestURI
	if requestURI == "" {
		requestURI = r.URL.RequestURI()
	}
	if cfg.maxURLBytes > 0 && int64(len(requestURI)) > cfg.maxURLBytes {
		return rejectRequest(http.StatusRequestURITooLong, "url_too_long", "请求URL过长")
	}
	decodedPath, err := decodeRequestValue(r.URL.EscapedPath())
	if err != nil {
		return rejectRequest(http.StatusBadRequest, "invalid_path_encoding", "请求路径编码不正确")
	}
	if !utf8.ValidString(decodedPath) || hasControlCharacter(decodedPath) {
		return rejectRequest(http.StatusBadRequest, "control_character_in_path", "请求路径包含非法控制字符")
	}
	if strings.Contains(decodedPath, "\\") {
		return rejectRequest(http.StatusForbidden, "backslash_in_path", "请求包含不安全路径")
	}
	for segment := range strings.SplitSeq(decodedPath, "/") {
		if segment == ".." {
			return rejectRequest(http.StatusForbidden, "path_traversal", "请求包含路径穿越特征")
		}
	}
	decodedQuery, err := decodeRequestValue(strings.ReplaceAll(r.URL.RawQuery, "+", " "))
	if err != nil {
		return rejectRequest(http.StatusBadRequest, "invalid_query_encoding", "请求参数编码不正确")
	}
	if !utf8.ValidString(decodedQuery) || hasControlCharacter(decodedQuery) {
		return rejectRequest(http.StatusBadRequest, "invalid_query_character", "请求参数包含非法字符")
	}
	for _, pattern := range queryAttackPatterns {
		if pattern.MatchString(decodedQuery) {
			return rejectRequest(http.StatusForbidden, "malicious_query_payload", "请求参数包含不安全内容")
		}
	}

	contentType := r.Header.Get("Content-Type")
	mediaType := ""
	if contentType != "" {
		var params map[string]string
		mediaType, params, err = mime.ParseMediaType(contentType)
		if err != nil || len(params) > 16 {
			return rejectRequest(http.StatusBadRequest, "invalid_content_type", "Content-Type不正确")
		}
	}
	maxBodyBytes := cfg.maxBodyBytes
	if mediaType == "multipart/form-data" {
		maxBodyBytes = cfg.maxUploadBodyBytes
	}
	if maxBodyBytes > 0 && r.ContentLength > maxBodyBytes {
		return rejectRequest(http.StatusRequestEntityTooLarge, "body_too_large", "请求体过大")
	}
	return nil
}

func decodeRequestValue(raw string) (string, error) {
	decoded := raw
	for round := range maxRequestGuardDecodeRounds {
		next, err := url.PathUnescape(decoded)
		if err != nil {
			if round == 0 {
				return "", err
			}
			break
		}
		if next == decoded {
			break
		}
		decoded = next
	}
	next, err := url.PathUnescape(decoded)
	if err == nil && next != decoded {
		return "", gerror.New("request encoding nested too deeply")
	}
	return decoded, nil
}

func hasControlCharacter(value string) bool {
	for _, char := range value {
		if char < 0x20 || char == 0x7f {
			return true
		}
	}
	return false
}

func rejectRequest(status int, reason, message string) *requestRejection {
	return &requestRejection{status: status, reason: reason, message: message}
}
