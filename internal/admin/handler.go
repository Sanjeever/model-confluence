package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Sanjeever/model-confluence/internal/apperr"
	"github.com/Sanjeever/model-confluence/internal/gateway"
	"github.com/Sanjeever/model-confluence/internal/httpx"
	"github.com/Sanjeever/model-confluence/internal/oauthlogin"
	"github.com/Sanjeever/model-confluence/internal/protocol"
	"github.com/Sanjeever/model-confluence/internal/store"
)

const (
	sessionCookie = "mc_session"
	csrfCookie    = "mc_csrf"
)

type Handler struct {
	store         *store.Store
	clientIP      *httpx.ClientIPResolver
	limiter       *loginLimiter
	tester        upstreamTester
	logins        *oauthlogin.Manager
	retentionDays int
}

type upstreamTester interface {
	TestModel(context.Context, string, string) (int, []byte, string)
	ListProviderModels(context.Context, int64) (*gateway.ModelCatalog, error)
	ProbeCatalog(context.Context, store.Provider) (*gateway.ModelCatalog, error)
}

func NewHandler(store *store.Store, clientIP *httpx.ClientIPResolver, tester upstreamTester) *Handler {
	return &Handler{store: store, clientIP: clientIP, limiter: newLoginLimiter(), tester: tester, logins: oauthlogin.NewManager()}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.Handle("POST /api/admin/routes/explain", h.requireSession(h.requireCSRF(http.HandlerFunc(h.explainRoutes))))
	mux.Handle("POST /api/admin/models/{id}/checks", h.requireSession(h.requireCSRF(http.HandlerFunc(h.compatibility))))
	mux.Handle("GET /api/admin/models/{id}/checks", h.requireSession(http.HandlerFunc(h.compatibility)))
	mux.Handle("POST /api/admin/requests/{id}/replay", h.requireSession(h.requireCSRF(http.HandlerFunc(h.replay))))
	mux.Handle("GET /api/admin/upstream-keys/{id}/limits", h.requireSession(http.HandlerFunc(h.upstreamLimits)))
	mux.Handle("GET /api/admin/storage", h.requireSession(http.HandlerFunc(h.storageStatus)))
	mux.Handle("GET /api/admin/storage/cleanup", h.requireSession(http.HandlerFunc(h.cleanupLogs)))
	mux.Handle("POST /api/admin/storage/cleanup", h.requireSession(h.requireCSRF(http.HandlerFunc(h.cleanupLogs))))
	mux.HandleFunc("POST /api/admin/login", h.login)
	mux.Handle("GET /api/admin/session", h.requireSession(http.HandlerFunc(h.session)))
	mux.Handle("POST /api/admin/logout", h.requireSession(h.requireCSRF(http.HandlerFunc(h.logout))))
	mux.Handle("POST /api/admin/change-password", h.requireSession(h.requireCSRF(http.HandlerFunc(h.changePassword))))
	mux.Handle("GET /api/admin/overview", h.requireSession(http.HandlerFunc(h.overview)))
	mux.Handle("GET /api/admin/live-routing", h.requireSession(http.HandlerFunc(h.liveRouting)))
	mux.Handle("GET /api/admin/live-routing/catalog", h.requireSession(http.HandlerFunc(h.liveRoutingCatalog)))
	mux.Handle("GET /api/admin/performance", h.requireSession(http.HandlerFunc(h.performance)))
	mux.Handle("GET /api/admin/health", h.requireSession(http.HandlerFunc(h.health)))
	mux.Handle("POST /api/admin/upstream-keys/{id}/reset-runtime", h.requireSession(h.requireCSRF(http.HandlerFunc(h.resetUpstreamKeyRuntime))))
	mux.Handle("PATCH /api/admin/upstream-keys/{id}", h.requireSession(h.requireCSRF(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.updateEnabled(w, r, h.store.SetUpstreamKeyEnabled) }))))
	mux.Handle("POST /api/admin/providers/{id}/auth-files", h.requireSession(h.requireCSRF(http.HandlerFunc(h.uploadAuthFile))))
	mux.Handle("DELETE /api/admin/providers/{id}/auth-files/{key_id}", h.requireSession(h.requireCSRF(http.HandlerFunc(h.deleteAuthFile))))
	mux.Handle("POST /api/admin/providers/{id}/logins", h.requireSession(h.requireCSRF(http.HandlerFunc(h.startProviderLogin))))
	mux.Handle("GET /api/admin/providers/{id}/logins/{login_id}", h.requireSession(http.HandlerFunc(h.providerLoginStatus)))
	mux.Handle("DELETE /api/admin/providers/{id}/logins/{login_id}", h.requireSession(h.requireCSRF(http.HandlerFunc(h.cancelProviderLogin))))
	mux.Handle("POST /api/admin/providers/{id}/logins/{login_id}/callback", h.requireSession(h.requireCSRF(http.HandlerFunc(h.submitProviderLogin))))
	mux.Handle("GET /api/admin/costs", h.requireSession(http.HandlerFunc(h.costs)))
	mux.Handle("GET /api/admin/model-names", h.requireSession(http.HandlerFunc(h.modelNames)))
	mux.Handle("GET /api/admin/requests", h.requireSession(http.HandlerFunc(h.listRequests)))
	mux.Handle("GET /api/admin/request-sessions", h.requireSession(http.HandlerFunc(h.requestSessions)))
	mux.Handle("GET /api/admin/request-sessions/{ref}", h.requireSession(http.HandlerFunc(h.requestSessions)))
	mux.Handle("GET /api/admin/requests/{id}", h.requireSession(http.HandlerFunc(h.requestDetail)))
	mux.Handle("GET /api/admin/requests/{id}/cache-comparison", h.requireSession(http.HandlerFunc(h.cacheComparison)))
	mux.Handle("GET /api/admin/access-keys", h.requireSession(http.HandlerFunc(h.listAccessKeys)))
	mux.Handle("GET /api/admin/access-key-options", h.requireSession(http.HandlerFunc(h.listAccessKeyOptions)))
	mux.Handle("GET /api/admin/access-keys/{id}", h.requireSession(http.HandlerFunc(h.activeAccessKey)))
	mux.Handle("POST /api/admin/access-keys", h.requireSession(h.requireCSRF(http.HandlerFunc(h.createAccessKey))))
	mux.Handle("PATCH /api/admin/access-keys/{id}", h.requireSession(h.requireCSRF(http.HandlerFunc(h.updateAccessKey))))
	mux.Handle("PUT /api/admin/access-keys/{id}", h.requireSession(h.requireCSRF(http.HandlerFunc(h.editAccessKey))))
	mux.Handle("DELETE /api/admin/access-keys/{id}", h.requireSession(h.requireCSRF(http.HandlerFunc(h.deleteAccessKey))))
	mux.Handle("GET /api/admin/providers", h.requireSession(http.HandlerFunc(h.listProviders)))
	mux.Handle("GET /api/admin/providers/{id}", h.requireSession(http.HandlerFunc(h.getProvider)))
	mux.Handle("GET /api/admin/provider-options", h.requireSession(http.HandlerFunc(h.listProviderOptions)))
	mux.Handle("GET /api/admin/providers/{id}/models", h.requireSession(http.HandlerFunc(h.providerModels)))
	mux.Handle("POST /api/admin/providers", h.requireSession(h.requireCSRF(http.HandlerFunc(h.createProvider))))
	mux.Handle("POST /api/admin/providers/probe", h.requireSession(h.requireCSRF(http.HandlerFunc(h.probeProvider))))
	mux.Handle("PATCH /api/admin/providers/{id}", h.requireSession(h.requireCSRF(http.HandlerFunc(h.updateProvider))))
	mux.Handle("PUT /api/admin/providers/{id}", h.requireSession(h.requireCSRF(http.HandlerFunc(h.editProvider))))
	mux.Handle("DELETE /api/admin/providers/{id}", h.requireSession(h.requireCSRF(http.HandlerFunc(h.deleteProvider))))
	mux.Handle("GET /api/admin/models", h.requireSession(http.HandlerFunc(h.listModels)))
	mux.Handle("GET /api/admin/models/{id}", h.requireSession(http.HandlerFunc(h.getModel)))
	mux.Handle("POST /api/admin/models", h.requireSession(h.requireCSRF(http.HandlerFunc(h.createModel))))
	mux.Handle("POST /api/admin/models/{id}/test", h.requireSession(h.requireCSRF(http.HandlerFunc(h.testModel))))
	mux.Handle("PATCH /api/admin/models/{id}", h.requireSession(h.requireCSRF(http.HandlerFunc(h.updateModel))))
	mux.Handle("PUT /api/admin/models/{id}", h.requireSession(h.requireCSRF(http.HandlerFunc(h.editModel))))
	mux.Handle("DELETE /api/admin/models/{id}", h.requireSession(h.requireCSRF(http.HandlerFunc(h.deleteModel))))
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	ip := h.clientIP.Resolve(r)
	now := time.Now()
	if !h.limiter.allowed(ip, now) {
		httpx.WriteJSON(w, http.StatusTooManyRequests, map[string]string{"error_code": "login_rate_limited", "error": "登录失败次数过多，请稍后再试"})
		return
	}
	var input struct {
		Password string `json:"password"`
	}
	if !httpx.DecodeJSON(w, r, &input) {
		return
	}
	if err := h.store.CheckAdminPassword(input.Password); err != nil {
		h.limiter.failed(ip, now)
		httpx.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error_code": "incorrect_password", "error": "密码错误"})
		return
	}
	session, err := h.store.CreateSession()
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error_code": "session_create_failed", "error": "无法创建登录会话"})
		return
	}
	csrf, err := store.NewToken(24)
	if err != nil {
		h.store.DeleteSession(session.Token)
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error_code": "session_create_failed", "error": "无法创建登录会话"})
		return
	}
	h.limiter.reset(ip)
	h.setCookie(w, sessionCookie, session.Token, true, time.Until(session.ExpiresAt))
	h.setCookie(w, csrfCookie, csrf, false, time.Until(session.ExpiresAt))
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"authenticated": true})
}

func (h *Handler) session(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"authenticated": true})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	cookie, _ := r.Cookie(sessionCookie)
	if cookie != nil {
		h.logins.CancelOwner(cookie.Value)
		_ = h.store.DeleteSession(cookie.Value)
	}
	h.clearCookie(w, sessionCookie, true)
	h.clearCookie(w, csrfCookie, false)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	var input struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if !httpx.DecodeJSON(w, r, &input) {
		return
	}
	if len(input.NewPassword) < 12 {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "password_too_short", "error": "新密码至少需要 12 个字符"})
		return
	}
	if err := h.store.CheckAdminPassword(input.CurrentPassword); err != nil {
		httpx.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error_code": "incorrect_current_password", "error": "当前密码错误"})
		return
	}
	h.logins.CancelOwner("")
	if err := h.store.ResetAdminPassword(input.NewPassword); err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error_code": "password_change_failed", "error": "无法修改密码"})
		return
	}
	h.clearCookie(w, sessionCookie, true)
	h.clearCookie(w, csrfCookie, false)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) overview(w http.ResponseWriter, _ *http.Request) {
	overview, err := h.store.Overview()
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, apperr.From(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, overview)
}

func (h *Handler) performance(w http.ResponseWriter, r *http.Request) {
	createdFrom, createdTo, valid := requestTimeRange(w, r)
	if !valid {
		return
	}
	performance, err := h.store.PerformanceOverview(r.Context(), createdFrom, createdTo)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, apperr.From(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, performance)
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	health, err := h.store.HealthStatus()
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, apperr.From(err))
		return
	}
	cooldowns := []gateway.CandidateCooldown{}
	if live, ok := h.tester.(interface {
		CandidateCooldowns() []gateway.CandidateCooldown
	}); ok {
		cooldowns = live.CandidateCooldowns()
	}
	httpx.WriteJSON(w, http.StatusOK, struct {
		store.HealthOverview
		CandidateCooldowns []gateway.CandidateCooldown `json:"candidate_cooldowns"`
	}{health, cooldowns})
}

func (h *Handler) resetUpstreamKeyRuntime(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "invalid_upstream_key_id", "error": "无效的上游密钥 ID"})
		return
	}
	if err := h.store.ResetUpstreamKeyRuntime(id); err != nil {
		writeStoreError(w, err, "upstream_key_not_found", "上游密钥不存在")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) costs(w http.ResponseWriter, r *http.Request) {
	createdFrom, createdTo, valid := requestTimeRange(w, r)
	if !valid {
		return
	}
	usage, err := h.store.UsageBreakdown(r.Context(), createdFrom, createdTo, strings.TrimSpace(r.URL.Query().Get("virtual_model")))
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, apperr.From(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, usage)
}

func (h *Handler) modelNames(w http.ResponseWriter, _ *http.Request) {
	names, err := h.store.VirtualModelNames()
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, apperr.From(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, names)
}

func (h *Handler) cacheComparison(w http.ResponseWriter, r *http.Request) {
	result, err := h.store.CompareCacheInputs(r.Context(), r.PathValue("id"), r.URL.Query().Get("previous_id"))
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, apperr.From(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) requestSessions(w http.ResponseWriter, r *http.Request) {
	page, size, ok := paginationQuery(w, r)
	if !ok {
		return
	}
	if ref := r.PathValue("ref"); ref != "" {
		timeline, err := h.store.SessionTimeline(r.Context(), ref, page, size)
		if errors.Is(err, sql.ErrNoRows) {
			httpx.WriteJSON(w, http.StatusNotFound, map[string]string{"error_code": "request_session_not_found", "error": "请求会话不存在"})
			return
		}
		if err != nil {
			httpx.WriteJSON(w, http.StatusInternalServerError, apperr.From(err))
			return
		}
		httpx.WriteJSON(w, http.StatusOK, timeline)
		return
	}
	from, to, ok := requestTimeRange(w, r)
	if !ok {
		return
	}
	key, ok := optionalIDQuery(w, r, "access_key_id")
	if !ok {
		return
	}
	sessions, err := h.store.ListSessions(r.Context(), from, to, key, page, size)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, apperr.From(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sessions)
}

func (h *Handler) listRequests(w http.ResponseWriter, r *http.Request) {
	page, ok := positiveQuery(w, r, "page", 1, 0)
	if !ok {
		return
	}
	pageSize, ok := positiveQuery(w, r, "page_size", 10, 100)
	if !ok {
		return
	}
	createdFrom, createdTo, valid := requestTimeRange(w, r)
	if !valid {
		return
	}
	accessKeyID, ok := optionalIDQuery(w, r, "access_key_id")
	if !ok {
		return
	}
	q := r.URL.Query()
	requests, err := h.store.ListRequests(page, pageSize, strings.TrimSpace(q.Get("request_id")), accessKeyID, createdFrom, createdTo, store.RequestFilters{
		Status: q.Get("status"), Provider: strings.TrimSpace(q.Get("provider")), VirtualModel: strings.TrimSpace(q.Get("virtual_model")),
		UpstreamModel: strings.TrimSpace(q.Get("upstream_model")), InboundProtocol: q.Get("inbound_protocol"), UpstreamProtocol: q.Get("upstream_protocol"),
	})
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, apperr.From(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, requests)
}

func (h *Handler) requestDetail(w http.ResponseWriter, r *http.Request) {
	detail, err := h.store.RequestDetail(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			httpx.WriteJSON(w, http.StatusNotFound, map[string]string{"error_code": "request_not_found", "error": "使用记录不存在"})
			return
		}
		httpx.WriteJSON(w, http.StatusInternalServerError, apperr.From(err))
		return
	}
	if detail.InputTokens == nil && detail.CacheReadTokens == nil && detail.OutputTokens == nil {
		for index := len(detail.Attempts) - 1; index >= 0; index-- {
			attempt := detail.Attempts[index]
			if attempt.Status != "completed" || attempt.ResponseBody == "" || attempt.UpstreamProtocol == "" {
				continue
			}
			usage, _, usageErr := protocol.ExtractUsage([]byte(attempt.ResponseBody), attempt.UpstreamProtocol, attempt.UpstreamStream)
			if usageErr == nil {
				detail.InputTokens = toInt64Pointer(usage.InputTokens)
				detail.CacheReadTokens = toInt64Pointer(usage.CacheReadTokens)
				detail.CacheWriteTokens = toInt64Pointer(usage.CacheWriteTokens)
				detail.OutputTokens = toInt64Pointer(usage.OutputTokens)
				detail.ReasoningTokens = toInt64Pointer(usage.ReasoningTokens)
				detail.TotalTokens = toInt64Pointer(usage.TotalTokens)
			}
			break
		}
	}

	if detail.Stream && !detail.PayloadPruned {
		detail.ResponseSummary = summaryPointer(protocol.SummarizeStream([]byte(detail.ResponseBody), detail.InboundProtocol))
	}
	for index := range detail.Attempts {
		attempt := &detail.Attempts[index]
		if attempt.UpstreamStream && !attempt.PayloadPruned {
			attempt.ResponseSummary = summaryPointer(protocol.SummarizeStream([]byte(attempt.ResponseBody), attempt.UpstreamProtocol))
		}
	}

	httpx.WriteJSON(w, http.StatusOK, detail)
}

func summaryPointer(value protocol.StreamSummary) *protocol.StreamSummary {
	return &value
}

func toInt64Pointer(value *int) *int64 {
	if value == nil {
		return nil
	}
	converted := int64(*value)
	return &converted
}

func (h *Handler) listAccessKeys(w http.ResponseWriter, r *http.Request) {
	page, pageSize, ok := paginationQuery(w, r)
	if !ok {
		return
	}
	enabled, ok := enabledQuery(w, r)
	if !ok {
		return
	}
	keys, err := h.store.ListAccessKeysPage(page, pageSize, strings.TrimSpace(r.URL.Query().Get("name")), enabled)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, apperr.From(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, keys)
}

func (h *Handler) activeAccessKey(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteJSON(w, 400, map[string]string{"error_code": "access_key_not_found", "error": "访问密钥不存在"})
		return
	}
	key, err := h.store.ActiveAccessKey(id)
	if err != nil {
		writeStoreError(w, err, "inactive_access_key", "访问密钥已失效")
		return
	}
	httpx.WriteJSON(w, 200, key)
}

func (h *Handler) listAccessKeyOptions(w http.ResponseWriter, _ *http.Request) {
	options, err := h.store.ListAccessKeyOptions()
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, apperr.From(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, options)
}

func (h *Handler) createAccessKey(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name      string     `json:"name"`
		ExpiresAt *time.Time `json:"expires_at"`
	}
	if !httpx.DecodeJSON(w, r, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "name_required", "error": "名称不能为空"})
		return
	}
	key, err := h.store.CreateAccessKey(input.Name, input.ExpiresAt)
	if err != nil {
		httpx.WriteJSON(w, http.StatusConflict, apperr.From(err))
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, key)
}

func (h *Handler) updateAccessKey(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "invalid_key_id", "error": "无效的密钥 ID"})
		return
	}
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	if !httpx.DecodeJSON(w, r, &input) {
		return
	}
	if input.Enabled == nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "missing_enabled", "error": "enabled 不能为空"})
		return
	}
	if err := h.store.SetAccessKeyEnabled(id, *input.Enabled); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			httpx.WriteJSON(w, http.StatusNotFound, map[string]string{"error_code": "access_key_not_found", "error": "访问密钥不存在"})
			return
		}
		httpx.WriteJSON(w, http.StatusInternalServerError, apperr.From(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) editAccessKey(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "invalid_key_id", "error": "无效的密钥 ID"})
		return
	}
	var input struct {
		Name      string     `json:"name"`
		ExpiresAt *time.Time `json:"expires_at"`
		Enabled   bool       `json:"enabled"`
	}
	if !httpx.DecodeJSON(w, r, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "name_required", "error": "名称不能为空"})
		return
	}
	if err := h.store.UpdateAccessKey(id, input.Name, input.ExpiresAt, input.Enabled); err != nil {
		writeStoreError(w, err, "access_key_not_found", "访问密钥不存在")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) deleteAccessKey(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "invalid_key_id", "error": "无效的密钥 ID"})
		return
	}
	result, err := h.store.DeleteAccessKey(id)
	if err != nil {
		writeStoreError(w, err, "access_key_not_found", "访问密钥不存在")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) getProvider(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "invalid_provider_id", "error": "无效的供应商 ID"})
		return
	}
	provider, err := h.store.GetProvider(id)
	if err != nil {
		writeStoreError(w, err, "provider_not_found", "供应商不存在")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, provider)
}

func (h *Handler) listProviders(w http.ResponseWriter, r *http.Request) {
	page, pageSize, ok := paginationQuery(w, r)
	if !ok {
		return
	}
	enabled, ok := enabledQuery(w, r)
	if !ok {
		return
	}
	authType := strings.TrimSpace(r.URL.Query().Get("auth_type"))
	if authType != "" && authType != "bearer" && authType != "x-api-key" && authType != "custom" && authType != "oauth" {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "invalid_auth_type", "error": "auth_type 参数无效"})
		return
	}
	providers, err := h.store.ListProvidersPage(page, pageSize, strings.TrimSpace(r.URL.Query().Get("name")), authType, enabled)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, apperr.From(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, providers)
}

func (h *Handler) listProviderOptions(w http.ResponseWriter, _ *http.Request) {
	providers, err := h.store.ListProviderOptions()
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, apperr.From(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, providers)
}

func (h *Handler) providerModels(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "invalid_provider_id", "error": "无效的供应商 ID"})
		return
	}
	models, err := h.tester.ListProviderModels(r.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, sql.ErrNoRows):
			httpx.WriteJSON(w, http.StatusNotFound, map[string]string{"error_code": "provider_not_found", "error": "供应商不存在"})
		case errors.Is(err, gateway.ErrProviderNoEndpoint), errors.Is(err, gateway.ErrProviderNoKey), errors.Is(err, gateway.ErrProviderModelsUnsupported):
			httpx.WriteJSON(w, http.StatusBadRequest, apperr.From(err))
		default:
			httpx.WriteJSON(w, http.StatusBadGateway, apperr.From(err))
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, models)
}

func (h *Handler) probeProvider(w http.ResponseWriter, r *http.Request) {
	input, ok := decodeProviderInput(w, r)
	if !ok {
		return
	}
	if input.Kind != store.ProviderGeneric && input.Kind != "" {
		httpx.WriteJSON(w, 400, map[string]string{"error_code": "invalid_provider_type", "error": "供应商类型无效"})
		return
	}
	p := store.Provider{AuthType: input.AuthType, AuthHeader: input.AuthHeader, StaticHeaders: input.StaticHeaders, Endpoints: input.Endpoints}
	for _, k := range input.Keys {
		if k.ID == 0 && (k.Enabled == nil || *k.Enabled) {
			p.Keys = append(p.Keys, store.UpstreamKey{Enabled: true, Secret: k.Secret, ExpiresAt: k.ExpiresAt})
		}
	}
	result, err := h.tester.ProbeCatalog(r.Context(), p)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadGateway, apperr.From(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) createProvider(w http.ResponseWriter, r *http.Request) {
	input, ok := decodeProviderInput(w, r)
	if !ok {
		return
	}
	provider, err := h.store.CreateProvider(input)
	if err != nil {
		httpx.WriteJSON(w, http.StatusConflict, apperr.From(err))
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, provider)
}

func (h *Handler) updateProvider(w http.ResponseWriter, r *http.Request) {
	h.updateEnabled(w, r, h.store.SetProviderEnabled)
}

func (h *Handler) editProvider(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "invalid_provider_id", "error": "无效的供应商 ID"})
		return
	}
	input, ok := decodeProviderInput(w, r)
	if !ok {
		return
	}
	if err := h.store.UpdateProvider(id, input); err != nil {
		writeStoreError(w, err, "provider_not_found", "供应商不存在")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) deleteProvider(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "invalid_provider_id", "error": "无效的供应商 ID"})
		return
	}
	result, err := h.store.DeleteProvider(id)
	if errors.Is(err, store.ErrProviderInUse) {
		httpx.WriteJSON(w, http.StatusConflict, map[string]string{"error_code": "provider_in_use", "error": "供应商仍被模型路由使用，请先修改或删除相关模型路由"})
		return
	}
	if err != nil {
		writeStoreError(w, err, "provider_not_found", "供应商不存在")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) getModel(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "invalid_model_id", "error": "无效的模型 ID"})
		return
	}
	model, err := h.store.GetVirtualModel(id)
	if err != nil {
		writeStoreError(w, err, "route_not_found", "模型路由不存在")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, model)
}

func (h *Handler) listModels(w http.ResponseWriter, r *http.Request) {
	page, pageSize, ok := paginationQuery(w, r)
	if !ok {
		return
	}
	enabled, ok := enabledQuery(w, r)
	if !ok {
		return
	}
	models, err := h.store.ListVirtualModelsPage(page, pageSize, strings.TrimSpace(r.URL.Query().Get("name")), enabled)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, apperr.From(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, models)
}

func (h *Handler) createModel(w http.ResponseWriter, r *http.Request) {
	input, ok := h.decodeModelInput(w, r)
	if !ok {
		return
	}
	model, err := h.store.CreateVirtualModel(input)
	if err != nil {
		httpx.WriteJSON(w, http.StatusConflict, apperr.From(err))
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, model)
}

func (h *Handler) updateModel(w http.ResponseWriter, r *http.Request) {
	h.updateEnabled(w, r, h.store.SetVirtualModelEnabled)
}

func (h *Handler) testModel(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "invalid_model_id", "error": "无效的模型 ID"})
		return
	}
	model, err := h.store.VirtualModelName(id)
	if err != nil {
		writeStoreError(w, err, "route_not_found", "模型路由不存在")
		return
	}
	var input struct {
		Prompt string `json:"prompt"`
	}
	if !httpx.DecodeJSON(w, r, &input) {
		return
	}
	input.Prompt = strings.TrimSpace(input.Prompt)
	if input.Prompt == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "missing_prompt", "error": "测试内容不能为空"})
		return
	}
	status, body, requestID := h.tester.TestModel(r.Context(), model, input.Prompt)
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		httpx.WriteJSON(w, status, map[string]string{"error": gatewayErrorMessage(body), "request_id": requestID})
		return
	}
	var response json.RawMessage
	if err := json.Unmarshal(body, &response); err != nil {
		httpx.WriteJSON(w, http.StatusBadGateway, map[string]string{"error_code": "invalid_model_response", "error": "模型返回了无效的 JSON", "request_id": requestID})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"request_id": requestID, "response": response})
}

func gatewayErrorMessage(body []byte) string {
	var payload struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &payload) == nil && payload.Error.Message != "" {
		return payload.Error.Message
	}
	return strings.TrimSpace(string(body))
}

func (h *Handler) editModel(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "invalid_model_id", "error": "无效的模型 ID"})
		return
	}
	input, ok := h.decodeModelInput(w, r)
	if !ok {
		return
	}
	if err := h.store.UpdateVirtualModel(id, input); err != nil {
		writeStoreError(w, err, "route_not_found", "模型路由不存在")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) deleteModel(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "invalid_model_id", "error": "无效的模型 ID"})
		return
	}
	result, err := h.store.DeleteVirtualModel(id)
	if err != nil {
		writeStoreError(w, err, "route_not_found", "模型路由不存在")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) updateEnabled(w http.ResponseWriter, r *http.Request, update func(int64, bool) error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "invalid_id", "error": "无效的 ID"})
		return
	}
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	if !httpx.DecodeJSON(w, r, &input) {
		return
	}
	if input.Enabled == nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "missing_enabled", "error": "enabled 不能为空"})
		return
	}
	if err := update(id, *input.Enabled); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			httpx.WriteJSON(w, http.StatusNotFound, map[string]string{"error_code": "record_not_found", "error": "记录不存在"})
			return
		}
		httpx.WriteJSON(w, http.StatusInternalServerError, apperr.From(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func decodeProviderInput(w http.ResponseWriter, r *http.Request) (store.CreateProviderInput, bool) {
	var input struct {
		Kind          string                         `json:"kind"`
		Name          string                         `json:"name"`
		AuthType      string                         `json:"auth_type"`
		AuthHeader    string                         `json:"auth_header"`
		StaticHeaders map[string]string              `json:"static_headers"`
		QuotaCodes    []string                       `json:"quota_codes"`
		Endpoints     map[string]string              `json:"endpoints"`
		Keys          []store.CreateUpstreamKeyInput `json:"keys"`
	}
	if !httpx.DecodeJSON(w, r, &input) {
		return store.CreateProviderInput{}, false
	}
	input.Name = strings.TrimSpace(input.Name)
	input.AuthHeader = strings.TrimSpace(input.AuthHeader)
	if input.Kind == store.ProviderCodexOAuth || input.Kind == store.ProviderAntigravityOAuth {
		if input.Name == "" {
			httpx.WriteJSON(w, 400, map[string]string{"error_code": "name_required", "error": "名称不能为空"})
			return store.CreateProviderInput{}, false
		}
		return store.CreateProviderInput{Kind: input.Kind, Name: input.Name, AuthType: input.AuthType, AuthHeader: input.AuthHeader, StaticHeaders: input.StaticHeaders, QuotaCodes: input.QuotaCodes, Endpoints: input.Endpoints, Keys: input.Keys}, true
	}
	if input.Kind != "" && input.Kind != store.ProviderGeneric {
		httpx.WriteJSON(w, 400, map[string]string{"error_code": "invalid_provider_type", "error": "供应商类型无效"})
		return store.CreateProviderInput{}, false
	}

	if input.Name == "" || len(input.Endpoints) == 0 || len(input.Keys) == 0 {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "incomplete_provider", "error": "名称、至少一个协议端点和至少一把密钥不能为空"})
		return store.CreateProviderInput{}, false
	}
	if input.AuthType != "bearer" && input.AuthType != "x-api-key" && input.AuthType != "custom" {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "unsupported_auth", "error": "不支持的鉴权方式"})
		return store.CreateProviderInput{}, false
	}
	if input.AuthType == "custom" && input.AuthHeader == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "missing_header", "error": "自定义鉴权需要请求头名称"})
		return store.CreateProviderInput{}, false
	}
	for protocol, endpoint := range input.Endpoints {
		if !validProtocol(protocol) {
			httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"error_code": "unsupported_protocol", "error": "不支持的协议：" + protocol, "error_params": map[string]string{"name": protocol}})
			return store.CreateProviderInput{}, false
		}
		parsed, err := url.ParseRequestURI(endpoint)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"error_code": "invalid_endpoint", "error": "无效的上游端点：" + endpoint, "error_params": map[string]string{"name": endpoint}})
			return store.CreateProviderInput{}, false
		}
	}
	for _, key := range input.Keys {
		if key.ID == 0 && strings.TrimSpace(key.Secret) == "" {
			httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "missing_upstream_key", "error": "新增的上游密钥不能为空"})
			return store.CreateProviderInput{}, false
		}
	}
	return store.CreateProviderInput{Kind: input.Kind, Name: input.Name, AuthType: input.AuthType, AuthHeader: input.AuthHeader, StaticHeaders: input.StaticHeaders, QuotaCodes: input.QuotaCodes, Endpoints: input.Endpoints, Keys: input.Keys}, true
}

func (h *Handler) decodeModelInput(w http.ResponseWriter, r *http.Request) (store.CreateVirtualModelInput, bool) {
	var input struct {
		Name       string                       `json:"name"`
		Candidates []store.CreateCandidateInput `json:"candidates"`
	}
	if !httpx.DecodeJSON(w, r, &input) {
		return store.CreateVirtualModelInput{}, false
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || len(input.Candidates) == 0 {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "incomplete_model", "error": "虚拟模型名和至少一个候选不能为空"})
		return store.CreateVirtualModelInput{}, false
	}
	for _, candidate := range input.Candidates {
		if candidate.ProviderID <= 0 || strings.TrimSpace(candidate.UpstreamModel) == "" || len(candidate.Protocols) == 0 {
			httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "incomplete_candidate", "error": "候选供应商、真实模型名和协议入口不能为空"})
			return store.CreateVirtualModelInput{}, false
		}
		provider, err := h.store.ProviderByID(candidate.ProviderID)
		if err != nil {
			writeStoreError(w, err, "provider_not_found", "供应商不存在")
			return store.CreateVirtualModelInput{}, false
		}
		if provider.Kind != store.ProviderCodexOAuth && (candidate.DefaultMaxOutputTokens <= 0 || candidate.MaxOutputTokens < candidate.DefaultMaxOutputTokens) {
			httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "invalid_output_limit", "error": "最大输出 Token 配置无效"})
			return store.CreateVirtualModelInput{}, false
		}
		for _, entry := range candidate.Protocols {
			if !validProtocol(entry.Protocol) && !(provider.Kind == store.ProviderAntigravityOAuth && entry.Protocol == protocol.Antigravity) {
				httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"error_code": "unsupported_protocol", "error": "不支持的协议：" + entry.Protocol, "error_params": map[string]string{"name": entry.Protocol}})
				return store.CreateVirtualModelInput{}, false
			}
		}
	}
	return store.CreateVirtualModelInput{Name: input.Name, Candidates: input.Candidates}, true
}

func positiveQuery(w http.ResponseWriter, r *http.Request, name string, fallback, maximum int) (int, bool) {
	value := fallback
	if raw := r.URL.Query().Get(name); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 || (maximum > 0 && parsed > maximum) {
			httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"error_code": "invalid_parameter", "error": name + " 参数无效", "error_params": map[string]string{"name": name}})
			return 0, false
		}
		value = parsed
	}
	return value, true
}

func paginationQuery(w http.ResponseWriter, r *http.Request) (int, int, bool) {
	page, ok := positiveQuery(w, r, "page", 1, 0)
	if !ok {
		return 0, 0, false
	}
	pageSize, ok := positiveQuery(w, r, "page_size", 10, 100)
	if !ok {
		return 0, 0, false
	}
	return page, pageSize, true
}

func enabledQuery(w http.ResponseWriter, r *http.Request) (*bool, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get("enabled"))
	if raw == "" {
		return nil, true
	}
	enabled, err := strconv.ParseBool(raw)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "invalid_enabled", "error": "enabled 参数无效"})
		return nil, false
	}
	return &enabled, true
}

func optionalIDQuery(w http.ResponseWriter, r *http.Request, name string) (*int64, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return nil, true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"error_code": "invalid_parameter", "error": name + " 参数无效", "error_params": map[string]string{"name": name}})
		return nil, false
	}
	return &id, true
}

func requestTimeRange(w http.ResponseWriter, r *http.Request) (time.Time, time.Time, bool) {
	fromValue := strings.TrimSpace(r.URL.Query().Get("created_from"))
	toValue := strings.TrimSpace(r.URL.Query().Get("created_to"))
	if fromValue == "" && toValue == "" {
		today := time.Now().UTC()
		from := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
		return from, from.AddDate(0, 0, 1), true
	}
	if fromValue == "" || toValue == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "missing_time_bound", "error": "created_from 和 created_to 必须同时提供"})
		return time.Time{}, time.Time{}, false
	}
	from, err := time.Parse(time.RFC3339Nano, fromValue)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "invalid_start", "error": "created_from 参数无效"})
		return time.Time{}, time.Time{}, false
	}
	to, err := time.Parse(time.RFC3339Nano, toValue)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "invalid_end", "error": "created_to 参数无效"})
		return time.Time{}, time.Time{}, false
	}
	from = from.UTC()
	to = to.UTC()
	if !from.Before(to) {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error_code": "range_order", "error": "created_from 必须早于 created_to"})
		return time.Time{}, time.Time{}, false
	}
	return from, to, true
}

func writeStoreError(w http.ResponseWriter, err error, code, notFound string) {
	if errors.Is(err, sql.ErrNoRows) {
		httpx.WriteJSON(w, http.StatusNotFound, map[string]string{"error_code": code, "error": notFound})
		return
	}
	httpx.WriteJSON(w, http.StatusConflict, apperr.From(err))
}

func validProtocol(protocol string) bool {
	return protocol == "chat_completions" || protocol == "responses" || protocol == "messages"
}

func (h *Handler) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookie)
		if err != nil {
			httpx.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error_code": "unauthenticated", "error": "未登录"})
			return
		}
		if _, err := h.store.ValidateSession(cookie.Value); err != nil {
			if !errors.Is(err, sql.ErrNoRows) {
				httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error_code": "session_check_failed", "error": "无法验证登录会话"})
				return
			}
			httpx.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error_code": "session_expired", "error": "登录会话已失效"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) requireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(csrfCookie)
		if err != nil || cookie.Value == "" || r.Header.Get("X-CSRF-Token") != cookie.Value {
			httpx.WriteJSON(w, http.StatusForbidden, map[string]string{"error_code": "csrf_failed", "error": "CSRF 校验失败"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) setCookie(w http.ResponseWriter, name, value string, httpOnly bool, maxAge time.Duration) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: httpOnly, Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: int(maxAge.Seconds())})
}

func (h *Handler) clearCookie(w http.ResponseWriter, name string, httpOnly bool) {
	http.SetCookie(w, &http.Cookie{Name: name, Path: "/", HttpOnly: httpOnly, Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
}
