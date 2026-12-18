package seo

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/dujiao-next/internal/app/container"
	"github.com/dujiao-next/internal/i18n"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/gin-gonic/gin"
)

const (
	indexNowSettingKey       = "seo.indexnow.config"
	defaultIndexNowEndpoint  = "https://api.indexnow.org/IndexNow"
	indexNowMaxURLsPerSubmit = 10000
)

// IndexNowPushResult 描述一次 IndexNow 批量推送的执行结果。
type IndexNowPushResult struct {
	Endpoint       string `json:"endpoint"`
	Host           string `json:"host"`
	KeyLocation    string `json:"key_location"`
	SubmittedCount int    `json:"submitted_count"`
	StatusCode     int    `json:"status_code"`
	Accepted       bool   `json:"accepted"`
	ResponseBody   string `json:"response_body,omitempty"`
}

// IndexNowService 负责管理站点 IndexNow 密钥验证文件与 URL 推送。
type IndexNowService struct {
	container  *container.Container
	httpClient *http.Client
	endpoint   string

	mu        sync.RWMutex
	cachedKey string
}

// NewIndexNowService 创建 IndexNow 服务。
func NewIndexNowService(c *container.Container) *IndexNowService {
	return &IndexNowService{
		container: c,
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
		endpoint: defaultIndexNowEndpoint,
	}
}

// GetOrCreateKey 读取或自动生成并持久化 32 位十六进制 IndexNow 密钥。
func (s *IndexNowService) GetOrCreateKey() (string, error) {
	if s == nil {
		return "", fmt.Errorf("indexnow service is nil")
	}

	s.mu.RLock()
	if s.cachedKey != "" {
		k := s.cachedKey
		s.mu.RUnlock()
		return k, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cachedKey != "" {
		return s.cachedKey, nil
	}

	if s.container != nil && s.container.SettingRepo != nil {
		if val, found, err := s.container.SettingRepo.GetByKey(indexNowSettingKey); err == nil && found && val != nil {
			if existing := strings.TrimSpace(asString(val["key"])); isValidIndexNowKey(existing) {
				s.cachedKey = existing
				return existing, nil
			}
		}
	}

	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate indexnow key: %w", err)
	}
	key := hex.EncodeToString(buf)

	if s.container != nil && s.container.SettingRepo != nil {
		if _, err := s.container.SettingRepo.Upsert(indexNowSettingKey, jsonmap.JSON{"key": key}); err != nil {
			return "", fmt.Errorf("persist indexnow key: %w", err)
		}
	}

	s.cachedKey = key
	return key, nil
}

// KeyVerificationMiddleware 拦截 GET/HEAD /<key>.txt，返回纯文本密钥供 Bing/Yandex 验证域名所有权。
func (s *IndexNowService) KeyVerificationMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if s == nil || c.Request == nil || c.Request.URL == nil {
			c.Next()
			return
		}
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			c.Next()
			return
		}
		p := c.Request.URL.Path
		if len(p) != 37 || !strings.HasPrefix(p, "/") || !strings.HasSuffix(p, ".txt") {
			c.Next()
			return
		}
		candidate := p[1:33]
		if !isValidIndexNowKey(candidate) {
			c.Next()
			return
		}

		key, err := s.GetOrCreateKey()
		if err != nil || key == "" || candidate != key {
			c.Next()
			return
		}

		c.Header("Cache-Control", "public, max-age=300")
		c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(key))
		c.Abort()
	}
}

// Push 向 IndexNow 提交指定 URL 列表；当 customURLs 为空时自动拉取站点全量可索引 Sitemap URL。
func (s *IndexNowService) Push(ctx context.Context, baseURL string, customURLs []string) (*IndexNowPushResult, error) {
	if s == nil {
		return nil, fmt.Errorf("indexnow service is nil")
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("empty base url")
	}
	parsedBase, err := url.Parse(baseURL)
	if err != nil || parsedBase.Host == "" {
		return nil, fmt.Errorf("invalid base url: %s", baseURL)
	}

	key, err := s.GetOrCreateKey()
	if err != nil {
		return nil, err
	}

	sourceURLs := customURLs
	if len(sourceURLs) == 0 {
		if s.container == nil || s.container.SitemapService == nil {
			return nil, fmt.Errorf("sitemap service unavailable")
		}
		sourceURLs, err = s.container.SitemapService.CollectURLs(ctx, baseURL)
		if err != nil {
			return nil, fmt.Errorf("collect sitemap urls: %w", err)
		}
	}

	filtered := normalizeIndexNowURLs(parsedBase.Host, sourceURLs)
	if len(filtered) == 0 {
		return nil, fmt.Errorf("no valid urls to submit for host %s", parsedBase.Host)
	}
	if len(filtered) > indexNowMaxURLsPerSubmit {
		filtered = filtered[:indexNowMaxURLsPerSubmit]
	}

	keyLocation := baseURL + "/" + key + ".txt"
	payload := map[string]interface{}{
		"host":        parsedBase.Host,
		"key":         key,
		"keyLocation": keyLocation,
		"urlList":     filtered,
	}
	rawBody, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal indexnow payload: %w", err)
	}

	endpoint := s.endpoint
	if endpoint == "" {
		endpoint = defaultIndexNowEndpoint
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawBody))
	if err != nil {
		return nil, fmt.Errorf("build indexnow request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	client := s.httpClient
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send indexnow request: %w", err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return &IndexNowPushResult{
		Endpoint:       endpoint,
		Host:           parsedBase.Host,
		KeyLocation:    keyLocation,
		SubmittedCount: len(filtered),
		StatusCode:     resp.StatusCode,
		Accepted:       resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusAccepted,
		ResponseBody:   strings.TrimSpace(string(respBytes)),
	}, nil
}

// IndexNowAdminHandler 提供后台触发 IndexNow 全站/自定义 URL 推送的管理端接口。
type IndexNowAdminHandler struct {
	service   *IndexNowService
	container *container.Container
}

// NewIndexNowAdminHandler 创建 IndexNow 后台处理器。
func NewIndexNowAdminHandler(svc *IndexNowService, c *container.Container) *IndexNowAdminHandler {
	return &IndexNowAdminHandler{service: svc, container: c}
}

type indexNowPushRequest struct {
	URLs []string `json:"urls"`
}

// Push POST /api/v1/admin/seo/indexnow/push
func (h *IndexNowAdminHandler) Push(c *gin.Context) {
	if h == nil || h.service == nil {
		response.Error(c, response.CodeInternal, i18n.T(i18n.ResolveLocale(c), "error.internal_error"))
		return
	}

	var req indexNowPushRequest
	if c.Request != nil && c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Error(c, response.CodeBadRequest, i18n.T(i18n.ResolveLocale(c), "error.bad_request"))
			return
		}
	}

	baseURL := resolveSEOBaseURL(c, h.container)
	res, err := h.service.Push(c.Request.Context(), baseURL, req.URLs)
	if err != nil {
		response.Error(c, response.CodeInternal, err.Error())
		return
	}
	response.Success(c, res)
}

func isValidIndexNowKey(key string) bool {
	if len(key) != 32 {
		return false
	}
	for i := 0; i < len(key); i++ {
		ch := key[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f')) {
			return false
		}
	}
	return true
}

func normalizeIndexNowURLs(host string, rawURLs []string) []string {
	seen := make(map[string]struct{}, len(rawURLs))
	out := make([]string, 0, len(rawURLs))
	for _, raw := range rawURLs {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		u, err := url.Parse(trimmed)
		if err != nil || !strings.EqualFold(u.Host, host) {
			continue
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}
