package gateway

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Sanjeever/model-confluence/internal/antigravity"
	"github.com/Sanjeever/model-confluence/internal/apperr"
	"github.com/Sanjeever/model-confluence/internal/codex"
	"github.com/Sanjeever/model-confluence/internal/config"
	"github.com/Sanjeever/model-confluence/internal/httpx"
	"github.com/Sanjeever/model-confluence/internal/protocol"
	"github.com/Sanjeever/model-confluence/internal/store"
)

type Handler struct {
	antigravityOAuth        antigravity.OAuthClient
	oauthLocks              sync.Map
	oauthTokenEndpoint      string
	store                   *store.Store
	clientIP                *httpx.ClientIPResolver
	maxBody                 int64
	streamIdleTimeout       time.Duration
	streamHeartbeatInterval time.Duration
	client                  *http.Client
	candidateMu             sync.Mutex
	candidates              map[int64]candidateFailure
	sessionAffinity         bool
	affinityMu              sync.Mutex
	affinities              map[affinityKey]affinityBinding
	activity                liveRoutingActivity
}

type candidateFailure struct {
	revision      int64
	count         int
	cooldownUntil time.Time
	probing       bool
}

func NewHandler(cfg config.Config, database *store.Store, clientIP *httpx.ClientIPResolver) *Handler {
	dialer := &net.Dialer{Timeout: cfg.ConnectTimeout, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment, DialContext: dialer.DialContext, ForceAttemptHTTP2: true,
		ResponseHeaderTimeout: cfg.ResponseHeaderTimeout, IdleConnTimeout: 90 * time.Second,
	}
	return &Handler{store: database, clientIP: clientIP, maxBody: cfg.MaxRequestBytes, streamIdleTimeout: cfg.StreamIdleTimeout, streamHeartbeatInterval: cfg.StreamHeartbeatInterval, client: &http.Client{Transport: transport}, candidates: make(map[int64]candidateFailure), sessionAffinity: cfg.SessionAffinity, antigravityOAuth: antigravity.OAuthClient{ID: cfg.AntigravityOAuthClientID, Secret: cfg.AntigravityOAuthClientSecret}}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/models", h.models)
	mux.HandleFunc("POST /v1/chat/completions", h.generate)
	mux.HandleFunc("POST /v1/responses", h.generate)
	mux.HandleFunc("POST /v1/messages", h.generate)
}

func (h *Handler) models(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authenticate(w, r, protocolFromPath(r.URL.Path)); !ok {
		return
	}
	names, err := h.store.EnabledModelNames()
	if err != nil {
		h.writeError(w, protocolChat, http.StatusInternalServerError, "gateway_error", err.Error(), "")
		return
	}
	data := make([]map[string]any, 0, len(names))
	for _, name := range names {
		data = append(data, map[string]any{"id": name, "object": "model", "owned_by": "model-confluence"})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"object": "list", "data": data})
}

func (h *Handler) generate(w http.ResponseWriter, r *http.Request) {
	inboundProtocol := protocolFromPath(r.URL.Path)
	accessKey, ok := h.authenticate(w, r, inboundProtocol)
	if !ok {
		return
	}
	h.generateAuthorized(w, r, inboundProtocol, &accessKey.ID, accessKey.Name)
}

func (h *Handler) TestModel(ctx context.Context, model, prompt string) (int, []byte, string) {
	body, _ := json.Marshal(map[string]any{
		"model":      model,
		"messages":   []map[string]string{{"role": "user", "content": prompt}},
		"max_tokens": 256,
		"stream":     false,
	})
	request := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "model-confluence-admin-test")
	recorder := httptest.NewRecorder()
	h.generateAuthorized(recorder, request, protocolChat, nil, "管理后台测试")
	return recorder.Code, recorder.Body.Bytes(), recorder.Header().Get("X-Request-ID")
}

var (
	ErrProviderModelsUnsupported = apperr.New("catalog_unsupported", "Codex OAuth 不支持模型列表，请手工填写真实模型名")
	ErrProviderNoEndpoint        = apperr.New("catalog_endpoint", "供应商尚未配置协议端点")
	ErrProviderNoKey             = apperr.New("catalog_key", "供应商没有可用的上游密钥")

	errUpstreamUnauthorized = apperr.New("upstream_auth", "上游密钥未通过鉴权")
)

const maxModelsBodyBytes = 8 << 20

// ListProviderModels 获取供配置候选时参考的目录，模型调用权限由上游在生成时校验。
func (h *Handler) ListProviderModels(ctx context.Context, providerID int64) (*ModelCatalog, error) {
	provider, err := h.store.ProviderByID(providerID)
	if err != nil {
		return nil, err
	}
	if provider.Kind == store.ProviderCodexOAuth {
		return nil, ErrProviderModelsUnsupported
	}
	if provider.Kind == store.ProviderAntigravityOAuth {
		models, err := h.antigravityModels(ctx, provider)
		return &ModelCatalog{Models: models}, err
	}
	return h.ProbeCatalog(ctx, provider)
}

func (h *Handler) readDirectory(ctx context.Context, endpoint string, fromMessages bool, provider store.Provider) ([]string, error) {
	var lastErr error
	for _, key := range provider.Keys {
		if !store.KeyAvailable(key) {
			continue
		}
		models, err := h.fetchProviderModels(ctx, endpoint, fromMessages, provider, key)
		if err == nil {
			return models, nil
		}
		if !errors.Is(err, errUpstreamUnauthorized) {
			return nil, err
		}
		lastErr = err
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, ErrProviderNoKey
}

func (h *Handler) fetchProviderModels(ctx context.Context, endpoint string, fromMessages bool, provider store.Provider, key store.UpstreamKey) ([]string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if fromMessages {
		// 显式扩大请求页大小，减少默认分页只显示部分模型的情况。
		query := request.URL.Query()
		query.Set("limit", "1000")
		request.URL.RawQuery = query.Encode()
	}
	applyProviderHeaders(request.Header, provider, key.Secret)
	if fromMessages && request.Header.Get("anthropic-version") == "" {
		request.Header.Set("anthropic-version", "2023-06-01")
	}
	client := *h.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, apperr.Wrap("upstream_request", fmt.Errorf("请求上游失败: %w", err), map[string]string{"detail": err.Error()})
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxModelsBodyBytes))
	if err != nil {
		return nil, apperr.Wrap("upstream_response", fmt.Errorf("读取上游响应失败: %w", err), map[string]string{"detail": err.Error()})
	}
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("%w（HTTP %d）", errUpstreamUnauthorized, response.StatusCode)
	}
	if response.StatusCode != http.StatusOK {
		detail := errorBodySnippet(body)
		return nil, apperr.Wrap("upstream_http", fmt.Errorf("上游返回 HTTP %d: %s", response.StatusCode, detail), map[string]string{"status": fmt.Sprint(response.StatusCode), "detail": detail})
	}
	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, apperr.Wrap("catalog_response", fmt.Errorf("模型列表响应不是有效 JSON: %w", err), map[string]string{"detail": err.Error()})
	}
	if payload.Data == nil {
		return nil, apperr.New("catalog_data_missing", "模型目录缺少 data 数组")
	}
	models := make([]string, 0, len(payload.Data))
	for _, item := range payload.Data {
		if item.ID != "" {
			models = append(models, item.ID)
		}
	}
	sort.Strings(models)
	return models, nil
}

func errorBodySnippet(body []byte) string {
	snippet := strings.TrimSpace(string(body))
	if len(snippet) > 200 {
		snippet = snippet[:200] + "…"
	}
	return snippet
}

func (h *Handler) generateAuthorized(w http.ResponseWriter, r *http.Request, inboundProtocol string, accessKeyID *int64, accessKeyName string) {
	options, _ := r.Context().Value(executionKey{}).(executionOptions)
	body, err := readBody(w, r, h.maxBody)
	if err != nil {
		return
	}
	started := time.Now()
	requestMeta, err := inspectRequest(body, inboundProtocol)
	requestID, tokenErr := store.NewToken(18)
	if tokenErr != nil {
		h.writeError(w, inboundProtocol, http.StatusInternalServerError, "gateway_error", tokenErr.Error(), "")
		return
	}
	requestID = "req_" + requestID
	w.Header().Set("X-Request-ID", requestID)

	headersJSON := marshalHeaders(r.Header)
	sessionRef, sessionSource := observedSession(r.Header, accessKeyID)
	entry := store.RequestStart{
		SessionRef: sessionRef, SessionSource: sessionSource,
		ID: requestID, AccessKeyID: accessKeyID, AccessKeyName: accessKeyName, VirtualModel: requestMeta.Model,
		InboundProtocol: inboundProtocol, InboundEndpoint: r.URL.Path, Stream: requestMeta.Stream, ReasoningEffort: requestMeta.Effort,
		ClientIP: h.clientIP.Resolve(r), UserAgent: r.UserAgent(), Headers: headersJSON, Body: body, CreatedAt: started.UTC(),
	}
	if startErr := h.store.StartRequest(entry); startErr != nil {
		h.writeError(w, inboundProtocol, http.StatusInternalServerError, "logging_error", startErr.Error(), requestID)
		return
	}
	h.activity.begin(entry)
	defer h.activity.remove(requestID)
	if options.ReplayOf != "" {
		if logErr := h.store.SaveRequestRouting(requestID, options.ReplayOf, nil); logErr != nil {
			h.finishError(w, inboundProtocol, requestID, started, 500, "logging_error", logErr.Error())
			return
		}
	}
	if err != nil {
		h.finishError(w, inboundProtocol, requestID, started, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}

	historyIDs, err := protocol.AntigravityHistoryIDs(body, inboundProtocol)
	if err != nil {
		h.finishError(w, inboundProtocol, requestID, started, 400, "invalid_request", err.Error())
		return
	}
	history := make(map[string]store.AntigravityToolHistory)
	for _, id := range historyIDs {
		if _, exists := history[id]; exists {
			continue
		}
		item, err := h.store.AntigravityToolHistory(accessKeyID, id)
		if err != nil {
			status, message := 500, "读取 Antigravity 工具历史失败"
			if errors.Is(err, sql.ErrNoRows) {
				status, message = 400, "Antigravity 工具历史不存在或不属于当前访问密钥，请重新开始工具调用"
			}
			h.finishError(w, inboundProtocol, requestID, started, status, "antigravity_history_error", message)
			return
		}
		history[id] = item
	}
	routes, decisions, err := h.store.ResolveRoutesExplained(store.RoutingRequirements{
		VirtualModel: requestMeta.Model, Protocol: inboundProtocol, Stream: requestMeta.Stream,
		Tools: requestMeta.Tools, ParallelTools: requestMeta.ParallelTools, Effort: requestMeta.Effort,
		CandidateID: options.CandidateID, UpstreamProtocol: options.UpstreamProtocol,
	})
	h.routeCooldowns(decisions)
	sessionID := requestSession(r.Header)
	if h.sessionAffinity && sessionID.source == "X-Session-ID" && len(sessionID.value) > 512 {
		h.finishError(w, inboundProtocol, requestID, started, 400, "invalid_request", "X-Session-ID 不能超过 512 字节")
		return
	}
	if h.sessionAffinity && sessionID.value != "" && len(sessionID.value) <= 512 && accessKeyID != nil {
		h.affinityRoutes(routes, sessionID, *accessKeyID)
		defer h.rememberAffinity(requestID, sessionID, *accessKeyID, routes)
	}
	if logErr := h.store.SaveRequestRouting(requestID, options.ReplayOf, decisions); logErr != nil {
		h.finishError(w, inboundProtocol, requestID, started, 500, "logging_error", logErr.Error())
		return
	}
	if err != nil {
		status := http.StatusInternalServerError
		code := "gateway_error"
		if errors.Is(err, store.ErrNoRoute) || errors.Is(err, sql.ErrNoRows) {
			status, code = http.StatusServiceUnavailable, "no_eligible_route"
		}
		h.finishError(w, inboundProtocol, requestID, started, status, code, err.Error())
		return
	}
	if len(history) > 0 {
		compatible := routes[:0]
		for _, route := range routes {
			matches := route.UpstreamProtocol == protocol.Antigravity
			for _, item := range history {
				matches = matches && route.Provider.ID == item.ProviderID && route.Key.ID == item.UpstreamKeyID && route.UpstreamModel == item.UpstreamModel
			}
			if matches {
				compatible = append(compatible, route)
			}
		}
		routes = compatible
		if len(routes) == 0 {
			h.finishError(w, inboundProtocol, requestID, started, 400, "antigravity_history_error", "Antigravity 工具历史要求原供应商、账号和真实模型，当前没有兼容路由")
			return
		}
	}

	oauthRetry := make(map[int64]int64)
	position := 0
	retryIndex := 0
	var invalidResponseErr error
	var stream *streamResponse
	if requestMeta.Stream {
		stream = newStreamResponse(h.streamHeartbeatInterval)
		stream.onContent = func() { h.activity.setStage(requestID, liveStreaming) }
		defer stream.Close()
	}
	finishError := func(status int, code, message string) {
		if stream != nil && stream.Committed() {
			h.finishStreamError(w, inboundProtocol, requestID, started, stream, code, message)
			return
		}
		h.finishError(w, inboundProtocol, requestID, started, status, code, message)
	}
	for index := 0; index < len(routes); index++ {
		route := routes[index]
		if (index == 0 || routes[index-1].CandidateID != route.CandidateID) && !h.candidateReady(route.CandidateID, route.CandidateRevision) {
			if err := h.store.AddRoutingEvent(requestID, store.RoutingEvent{CandidateID: route.CandidateID, KeyID: route.Key.ID, ActionCode: "skip", Action: "冷却或探测中，跳过候选"}); err != nil {
				finishError(500, "logging_error", err.Error())
				return
			}
			index = skipCandidate(routes, index, route.CandidateID)
			continue
		}
		if err := h.store.AddRoutingEvent(requestID, store.RoutingEvent{CandidateID: route.CandidateID, KeyID: route.Key.ID, ActionCode: "select", Action: "选择路由"}); err != nil {
			finishError(500, "logging_error", err.Error())
			return
		}
		if route.Provider.Kind == store.ProviderAntigravityOAuth {
			result := h.attemptAntigravity(w, r, route, inboundProtocol, requestID, started, body, stream, oauthRetry[route.Key.ID], &position, history)
			if result.finished {
				return
			}
			if result.status != 0 {
				finishError(result.status, "antigravity_error", result.err.Error())
				return
			}
			invalidResponseErr = result.err
			if result.retryRevision != 0 {
				h.activity.setStage(requestID, liveRetrying)
				oauthRetry[route.Key.ID] = result.retryRevision
				index--
				continue
			}
			if result.nextKey {
				h.candidateSucceeded(route.CandidateID, route.CandidateRevision)
			} else {
				h.candidateFailed(route.CandidateID, route.CandidateRevision)
				index = skipCandidate(routes, index, route.CandidateID)
			}
			if !h.waitBeforeRetry(r.Context(), &retryIndex, index+1 < len(routes), requestID, started) {
				return
			}
			continue
		}
		var upstreamBody []byte
		var conversion protocol.Conversion
		var ignored []string
		isCodex := route.Provider.Kind == store.ProviderCodexOAuth
		if isCodex {
			upstreamBody, ignored, err = codex.PrepareRequest(body, inboundProtocol, route.UpstreamModel)
		} else {
			upstreamBody, ignored, err = prepareGenericRequest(body, requestMeta, inboundProtocol, route, &conversion)
		}
		if err != nil {
			finishError(http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
		if requestMeta.Stream && route.UpstreamProtocol == protocol.Chat && route.ProtocolConfig.SupportsStreamUsage {
			upstreamBody, err = includeStreamUsage(upstreamBody)
			if err != nil {
				finishError(http.StatusBadRequest, "invalid_request", err.Error())
				return
			}
		}
		if !isCodex && route.UpstreamProtocol == protocol.Chat {
			upstreamBody, err = rewriteGroqReasoning(upstreamBody, route.UpstreamEndpoint)
			if err != nil {
				finishError(http.StatusBadRequest, "invalid_request", err.Error())
				return
			}
		}
		var credential store.OAuthCredential
		refreshed := false
		if isCodex {
			credential, refreshed, err = h.codexCredential(r.Context(), route.Key.ID, oauthRetry[route.Key.ID])
			if err != nil {
				if r.Context().Err() != nil {
					h.completeRequest(store.RequestResult{ID: requestID, Status: "cancelled", TotalMS: time.Since(started).Milliseconds(), ErrorMessage: r.Context().Err().Error(), CompletedAt: time.Now().UTC()})
					return
				}
				invalidResponseErr = err
				continue
			}
			route.Key.CredentialRevision = credential.Revision
		}
		outbound, err := http.NewRequestWithContext(r.Context(), http.MethodPost, route.UpstreamEndpoint, bytes.NewReader(upstreamBody))
		if err != nil {
			finishError(http.StatusInternalServerError, "gateway_error", err.Error())
			return
		}
		copyRequestHeaders(outbound.Header, r.Header)
		if route.UpstreamProtocol != inboundProtocol {
			stripSourceProtocolHeaders(outbound.Header)
			if route.UpstreamProtocol == protocol.Messages && outbound.Header.Get("anthropic-version") == "" {
				outbound.Header.Set("anthropic-version", "2023-06-01")
			}
		}
		if isCodex {
			codex.ApplyHeaders(outbound.Header, credential.Auth, route.UpstreamModel, upstreamBody)
		} else {
			applyProviderHeaders(outbound.Header, route.Provider, route.Key.Secret)
			if strings.EqualFold(outbound.URL.Hostname(), "opencode.ai") && strings.HasPrefix(outbound.URL.Path, "/inference/go/") {
				applyOpenCodeHeaders(outbound.Header, body, accessKeyID, requestID)
			}
		}
		attemptStarted := time.Now()
		attemptID, err := h.startAttempt(store.AttemptStart{
			RequestID: requestID, Position: position, ProviderID: route.Provider.ID, ProviderName: route.Provider.Name,
			UpstreamKeyID: route.Key.ID, UpstreamKeyName: route.Key.Name, CandidateID: route.CandidateID,
			UpstreamModel: route.UpstreamModel, Protocol: route.UpstreamProtocol, Endpoint: route.UpstreamEndpoint,
			UpstreamStream: requestMeta.Stream || isCodex, IgnoredParameters: ignored, Headers: marshalHeaders(outbound.Header), Body: upstreamBody, CreatedAt: attemptStarted.UTC(),
		})
		if err != nil {
			finishError(http.StatusInternalServerError, "logging_error", err.Error())
			return
		}
		position++
		upstreamStream := stream
		if isCodex {
			upstreamStream = nil
		}
		response, diagnostics, err := h.callUpstream(w, outbound, upstreamStream, attemptStarted)
		if err != nil {
			if r.Context().Err() != nil || errors.Is(err, errClientStreamWrite) {
				cancelErr := r.Context().Err()
				if cancelErr == nil {
					cancelErr = err
				}
				h.completeCancelled(w, stream, attemptID, requestID, attemptStarted, started, diagnostics, cancelErr)
				return
			}
			h.completeAttemptFailure(requestID, attemptID, attemptStarted, diagnostics, err)
			h.candidateFailed(route.CandidateID, route.CandidateRevision)
			index = skipCandidate(routes, index, route.CandidateID)
			if !h.waitBeforeRetry(r.Context(), &retryIndex, index+1 < len(routes), requestID, started) {
				return
			}
			continue
		}

		if observeErr := h.store.ObserveUpstreamLimits(route, requestID, response.Header); observeErr != nil {
			slog.Error("记录上游额度信息失败", "request_id", requestID, "error", observeErr)
		}
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			responseBody, readErr := io.ReadAll(response.Body)
			response.Body.Close()
			if readErr != nil {
				if isCodex && r.Context().Err() != nil {
					now := time.Now().UTC()
					message := r.Context().Err().Error()
					if logErr := h.completeAttempt(requestID, store.AttemptResult{ID: attemptID, Status: "cancelled", ResponseStatus: response.StatusCode, ResponseHeaders: marshalHeaders(response.Header), ResponseBody: responseBody, Diagnostics: diagnostics, TotalMS: time.Since(attemptStarted).Milliseconds(), ErrorMessage: message, CompletedAt: now}, nil); logErr != nil {
						finishError(http.StatusInternalServerError, "logging_error", logErr.Error())
						return
					}
					if logErr := h.completeRequest(store.RequestResult{ID: requestID, Status: "cancelled", TotalMS: time.Since(started).Milliseconds(), ErrorMessage: message, CompletedAt: now}); logErr != nil {
						finishError(http.StatusInternalServerError, "logging_error", logErr.Error())
					}
					return
				}
				h.completeAttemptFailure(requestID, attemptID, attemptStarted, diagnostics, readErr)
				if !h.waitBeforeRetry(r.Context(), &retryIndex, index+1 < len(routes), requestID, started) {
					return
				}
				continue
			}
			h.completeAttempt(requestID, store.AttemptResult{ID: attemptID, Status: "failed", ResponseStatus: response.StatusCode, ResponseHeaders: marshalHeaders(response.Header), ResponseBody: responseBody, Diagnostics: diagnostics, TotalMS: time.Since(attemptStarted).Milliseconds(), ErrorMessage: string(responseBody), CompletedAt: time.Now().UTC()}, nil)
			if isCodex && response.StatusCode == http.StatusUnauthorized && !refreshed && oauthRetry[route.Key.ID] == 0 {
				h.activity.setStage(requestID, liveRetrying)
				oauthRetry[route.Key.ID] = credential.Revision
				index--
				continue
			}
			if isCodex {
				failure := codex.ClassifyError(responseBody, response.StatusCode, time.Now())
				if stateErr := h.updateCodexKeyAfterError(route, failure, response.Header); stateErr != nil {
					finishError(500, "gateway_error", stateErr.Error())
					return
				}
			}
			code := extractErrorCode(responseBody)
			if code == "model_not_found" || code == "model_not_supported" {
				_ = h.store.MarkModelCandidate(route.CandidateID, route.CandidateRevision, "config_error", code)
				h.candidateSucceeded(route.CandidateID, route.CandidateRevision)
				index = skipCandidate(routes, index, route.CandidateID)
				if !h.waitBeforeRetry(r.Context(), &retryIndex, index+1 < len(routes), requestID, started) {
					return
				}
				continue
			}
			if shouldTryNextKey(response.StatusCode) {
				h.candidateSucceeded(route.CandidateID, route.CandidateRevision)
				if !isCodex {
					h.updateKeyAfterError(route, response.StatusCode, responseBody, response.Header)
				}
				if !h.waitBeforeRetry(r.Context(), &retryIndex, index+1 < len(routes), requestID, started) {
					return
				}
				continue
			}
			if response.StatusCode >= 500 {
				h.candidateFailed(route.CandidateID, route.CandidateRevision)
				index = skipCandidate(routes, index, route.CandidateID)
				if !h.waitBeforeRetry(r.Context(), &retryIndex, index+1 < len(routes), requestID, started) {
					return
				}
				continue
			}
			h.candidateSucceeded(route.CandidateID, route.CandidateRevision)
			finishError(response.StatusCode, "upstream_error", string(responseBody))
			return
		}

		_ = h.store.TouchUpstreamKey(route.Key.ID)
		if isCodex {
			err = h.proxyCodex(w, r.Context(), response, route, inboundProtocol, requestID, attemptID, started, attemptStarted, diagnostics, stream, clientWantsStreamUsage(body))
		} else if requestMeta.Stream {
			err = h.proxyStream(w, r.Context(), response, route.UpstreamProtocol, inboundProtocol, route.VirtualModel, requestID, attemptID, started, attemptStarted, diagnostics, stream, clientWantsStreamUsage(body), &conversion)
		} else {
			err = h.proxyBuffered(w, response, route.UpstreamProtocol, inboundProtocol, route.VirtualModel, requestID, attemptID, started, attemptStarted, diagnostics, &conversion)
		}
		if errors.Is(err, errStreamFailedAfterContent) {
			h.candidateFailed(route.CandidateID, route.CandidateRevision)
			return
		}
		if errors.Is(err, errCodexResponseFinished) {
			return
		}
		if err == nil {
			h.candidateSucceeded(route.CandidateID, route.CandidateRevision)
			return
		}
		invalidResponseErr = err
		if isCodex {
			if stream != nil && stream.contentSent {
				h.finishStreamError(w, inboundProtocol, requestID, started, stream, "upstream_error", err.Error())
				return
			}
			var failure *codex.UpstreamError
			if errors.As(err, &failure) {
				if failure.Status == 401 && !refreshed && oauthRetry[route.Key.ID] == 0 {
					h.activity.setStage(requestID, liveRetrying)
					oauthRetry[route.Key.ID] = credential.Revision
					index--
					continue
				}
				if stateErr := h.updateCodexKeyAfterError(route, failure, response.Header); stateErr != nil {
					finishError(500, "gateway_error", stateErr.Error())
					return
				}
				if failure.Code == "model_not_found" || failure.Code == "model_not_supported" {
					if stateErr := h.store.MarkModelCandidate(route.CandidateID, route.CandidateRevision, "config_error", failure.Code); stateErr != nil {
						finishError(500, "gateway_error", stateErr.Error())
						return
					}
				} else if shouldTryNextKey(failure.Status) {
					h.candidateSucceeded(route.CandidateID, route.CandidateRevision)
					if !h.waitBeforeRetry(r.Context(), &retryIndex, index+1 < len(routes), requestID, started) {
						return
					}
					continue
				} else if failure.Status < 500 {
					finishError(failure.Status, "upstream_error", failure.Error())
					return
				}
			}
		}
		h.candidateFailed(route.CandidateID, route.CandidateRevision)
		index = skipCandidate(routes, index, route.CandidateID)
		if !h.waitBeforeRetry(r.Context(), &retryIndex, index+1 < len(routes), requestID, started) {
			return
		}
	}
	if invalidResponseErr != nil {
		finishError(http.StatusBadGateway, "invalid_upstream_response", invalidResponseErr.Error())
		return
	}
	finishError(http.StatusServiceUnavailable, "upstream_unavailable", "所有可用密钥或候选均调用失败")
}

func (h *Handler) waitBeforeRetry(ctx context.Context, retryIndex *int, hasNext bool, requestID string, started time.Time) bool {
	if !hasNext {
		return true
	}
	h.activity.setStage(requestID, liveRetrying)
	delay := retryBackoff(*retryIndex)
	*retryIndex++
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		h.completeRequest(store.RequestResult{ID: requestID, Status: "cancelled", TotalMS: time.Since(started).Milliseconds(), ErrorMessage: ctx.Err().Error(), CompletedAt: time.Now().UTC()})
		return false
	}
}

func retryBackoff(retryIndex int) time.Duration {
	limit := 100 * time.Millisecond
	for range min(retryIndex, 5) {
		limit *= 2
	}
	if limit > 2*time.Second {
		limit = 2 * time.Second
	}
	floor := limit / 2
	return floor + time.Duration(rand.Int64N(int64(limit-floor)+1))
}

func (h *Handler) candidateReady(candidateID, revision int64) bool {
	h.candidateMu.Lock()
	defer h.candidateMu.Unlock()
	state, ok := h.candidates[candidateID]
	if !ok || state.revision < revision {
		delete(h.candidates, candidateID)
		return true
	}
	if state.revision > revision || state.cooldownUntil.IsZero() {
		return true
	}
	if time.Now().Before(state.cooldownUntil) || state.probing {
		return false
	}
	state.probing = true
	h.candidates[candidateID] = state
	return true
}

func (h *Handler) candidateFailed(candidateID, revision int64) {
	h.candidateMu.Lock()
	defer h.candidateMu.Unlock()
	if h.candidates == nil {
		h.candidates = make(map[int64]candidateFailure)
	}
	state := h.candidates[candidateID]
	if state.revision > revision {
		return
	}
	if state.revision < revision {
		state = candidateFailure{revision: revision}
	}
	state.count++
	if state.count >= 3 {
		state.cooldownUntil = time.Now().Add(30 * time.Second)
		state.probing = false
	}
	h.candidates[candidateID] = state
}

func (h *Handler) candidateSucceeded(candidateID, revision int64) {
	h.candidateMu.Lock()
	if h.candidates[candidateID].revision == revision {
		delete(h.candidates, candidateID)
	}
	h.candidateMu.Unlock()
}

func (h *Handler) completeCancelled(w http.ResponseWriter, stream *streamResponse, attemptID int64, requestID string, attemptStarted, started time.Time, diagnostics *store.AttemptDiagnostics, err error) {
	now := time.Now().UTC()
	h.completeAttempt(requestID, store.AttemptResult{ID: attemptID, Diagnostics: diagnostics, Status: "cancelled", TotalMS: time.Since(attemptStarted).Milliseconds(), ErrorMessage: err.Error(), CompletedAt: now}, nil)
	result := store.RequestResult{ID: requestID, Status: "cancelled", TotalMS: time.Since(started).Milliseconds(), ErrorMessage: err.Error(), CompletedAt: now}
	if stream != nil && stream.Committed() {
		result.ResponseStatus = stream.Status()
		result.ResponseHeaders = marshalHeaders(w.Header())
		result.ResponseBody = stream.Body()
	}
	h.completeRequest(result)
}

func (h *Handler) proxyBuffered(w http.ResponseWriter, response *http.Response, upstreamProtocol, inboundProtocol, virtualModel, requestID string, attemptID int64, started, attemptStarted time.Time, diagnostics *store.AttemptDiagnostics, conversion *protocol.Conversion) error {
	h.activity.setStage(requestID, liveReceiving)
	defer response.Body.Close()
	var body io.Reader = response.Body
	if h.streamIdleTimeout > 0 {
		body = newIdleTimeoutReader(response.Body, h.streamIdleTimeout)
	}
	rawBody, err := io.ReadAll(body)
	if err != nil {
		h.completeAttemptFailure(requestID, attemptID, attemptStarted, diagnostics, err)
		return err
	}
	diagnostics.FailureStage = "conversion"
	var clientBody []byte
	if upstreamProtocol == inboundProtocol {
		clientBody, err = rewriteModel(rawBody, virtualModel)
	} else {
		clientBody, err = conversion.Response(rawBody, upstreamProtocol, inboundProtocol, virtualModel)
	}
	if err != nil {
		h.completeAttempt(requestID, store.AttemptResult{ID: attemptID, Diagnostics: diagnostics, Status: "failed", ResponseStatus: response.StatusCode, ResponseHeaders: marshalHeaders(response.Header), ResponseBody: rawBody, TotalMS: time.Since(attemptStarted).Milliseconds(), ErrorMessage: err.Error(), CompletedAt: time.Now().UTC()}, err)
		return err
	}
	usage, rawUsage, usageErr := diagnostics.ExtractUsage(rawBody, upstreamProtocol, false)
	copyResponseHeaders(w.Header(), response.Header)
	w.Header().Del("Content-Length")
	w.WriteHeader(response.StatusCode)
	_, writeErr := w.Write(clientBody)
	status := "completed"
	errorMessage := ""
	if writeErr != nil {
		status, errorMessage = "cancelled", writeErr.Error()
	} else if usageErr != nil {
		errorMessage = "解析上游用量失败：" + usageErr.Error()
	}
	total := time.Since(started).Milliseconds()
	h.completeAttempt(requestID, store.AttemptResult{ID: attemptID, Status: status, ResponseStatus: response.StatusCode, ResponseHeaders: marshalHeaders(response.Header), ResponseBody: rawBody, RawUsageJSON: rawUsage, Diagnostics: diagnostics, TotalMS: time.Since(attemptStarted).Milliseconds(), ErrorMessage: errorMessage, CompletedAt: time.Now().UTC()}, nil)
	h.completeRequest(requestResult(requestID, status, response.StatusCode, marshalHeaders(w.Header()), clientBody, nil, total, errorMessage, usage))
	return nil
}

var errStreamFailedAfterContent = errors.New("stream failed after content")

func (h *Handler) proxyStream(w http.ResponseWriter, ctx context.Context, response *http.Response, upstreamProtocol, inboundProtocol, virtualModel, requestID string, attemptID int64, started, attemptStarted time.Time, diagnostics *store.AttemptDiagnostics, stream *streamResponse, includeUsage bool, conversion *protocol.Conversion) error {
	var body io.ReadCloser = response.Body
	if h.streamIdleTimeout > 0 {
		body = newIdleTimeoutReader(response.Body, h.streamIdleTimeout)
	}
	defer body.Close()
	w.Header().Set("X-Accel-Buffering", "no")
	reader := bufio.NewReader(body)
	var upstreamLog bytes.Buffer
	var firstContent, attemptContent *int64
	status := "completed"
	errorMessage := ""
	clientResponseStatus := response.StatusCode
	if stream.Committed() {
		clientResponseStatus = stream.Status()
	}
	committed := false
	converter, err := conversion.Stream(upstreamProtocol, inboundProtocol, virtualModel)
	if err != nil {
		status, errorMessage = "failed", err.Error()
	} else {
		diagnostics.FailureStage = "upstream_stream"
		converter.SetChatUsage(includeUsage)
		status, errorMessage, committed = proxyConvertedEvents(w, ctx, reader, stream, converter, response.StatusCode, response.Header, started, &upstreamLog, &firstContent, attemptStarted, &attemptContent)
	}
	usage, rawUsage, usageErr := diagnostics.ExtractUsage(upstreamLog.Bytes(), upstreamProtocol, true)
	if usageErr != nil && errorMessage == "" {
		errorMessage = "解析上游用量失败：" + usageErr.Error()
	}
	total := time.Since(started).Milliseconds()
	h.completeAttempt(requestID, store.AttemptResult{ID: attemptID, Status: status, ResponseStatus: response.StatusCode, ResponseHeaders: marshalHeaders(response.Header), ResponseBody: upstreamLog.Bytes(), RawUsageJSON: rawUsage, Diagnostics: diagnostics, FirstContentMS: attemptContent, TotalMS: time.Since(attemptStarted).Milliseconds(), ErrorMessage: errorMessage, CompletedAt: time.Now().UTC()}, nil)
	if status == "failed" && !committed {
		return errors.New(errorMessage)
	}
	if status == "failed" {
		stream.WriteError(w, inboundProtocol, "invalid_upstream_response", errorMessage, requestID)
		clientResponseStatus = stream.Status()
	}
	h.completeRequest(requestResult(requestID, status, clientResponseStatus, marshalHeaders(w.Header()), stream.Body(), firstContent, total, errorMessage, usage))
	if status == "failed" {
		return errStreamFailedAfterContent
	}
	return nil
}

func requestResult(id, status string, responseStatus int, headers string, body []byte, firstContent *int64, total int64, errorMessage string, usage protocol.Usage) store.RequestResult {
	return store.RequestResult{
		ID: id, Status: status, ResponseStatus: responseStatus, ResponseHeaders: headers, ResponseBody: body,
		InputTokens: int64Pointer(usage.InputTokens), CacheReadTokens: int64Pointer(usage.CacheReadTokens), CacheWriteTokens: int64Pointer(usage.CacheWriteTokens),
		OutputTokens: int64Pointer(usage.OutputTokens), ReasoningTokens: int64Pointer(usage.ReasoningTokens), TotalTokens: int64Pointer(usage.TotalTokens),
		FirstContentMS: firstContent, TotalMS: total, ErrorMessage: errorMessage, CompletedAt: time.Now().UTC(),
	}
}

func int64Pointer(value *int) *int64 {
	if value == nil {
		return nil
	}
	converted := int64(*value)
	return &converted
}

func proxyConvertedEvents(w http.ResponseWriter, ctx context.Context, reader *bufio.Reader, stream *streamResponse, converter *protocol.StreamConverter, responseStatus int, responseHeaders http.Header, started time.Time, upstreamLog *bytes.Buffer, firstContent **int64, attemptStarted time.Time, attemptContent **int64) (string, string, bool) {
	committed := false
	var pending bytes.Buffer
	readCtx, cancelRead := context.WithCancel(ctx)
	defer cancelRead()
	events := readStreamEvents(readCtx, reader)
	for {
		var event protocol.SSEEvent
		var err error
		select {
		case result, ok := <-events:
			if !ok {
				return "cancelled", ctx.Err().Error(), committed
			}
			event, err = result.event, result.err
		case <-stream.Heartbeat():
			if writeErr := stream.WriteHeartbeat(w); writeErr != nil {
				return "cancelled", writeErr.Error(), committed
			}
		case <-ctx.Done():
			return "cancelled", ctx.Err().Error(), committed
		}
		if len(event.Raw) > 0 {
			upstreamLog.Write(event.Raw)
			chunks, semantic, done, convertErr := converter.Convert(event)
			if convertErr != nil {
				return "failed", convertErr.Error(), committed
			}
			if semantic && *attemptContent == nil {
				*attemptContent = elapsedMS(attemptStarted)
			}
			if !committed {
				for _, chunk := range chunks {
					pending.Write(chunk)
				}
				if !semantic && !done {
					continue
				}
				chunks = [][]byte{pending.Bytes()}
			}
			for _, chunk := range chunks {
				if !stream.Committed() {
					copyResponseHeaders(w.Header(), responseHeaders)
					w.Header().Del("Content-Length")
					w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
					stream.Commit(w, responseStatus)
				}
				committed = true
				if writeErr := stream.Write(w, chunk); writeErr != nil {
					return "cancelled", writeErr.Error(), committed
				}
			}
			if semantic && len(chunks) > 0 && *firstContent == nil {
				*firstContent = elapsedMS(started)
				stream.markContent()
			}
			if done {
				return "completed", "", committed
			}
		}
		if err != nil {
			if ctx.Err() != nil {
				return "cancelled", ctx.Err().Error(), committed
			}
			if !errors.Is(err, io.EOF) {
				return "failed", err.Error(), committed
			}
			return "failed", "upstream stream ended before completion", committed
		}
		select {
		case <-ctx.Done():
			return "cancelled", ctx.Err().Error(), committed
		default:
		}
	}
}

func (h *Handler) authenticate(w http.ResponseWriter, r *http.Request, protocol string) (store.AccessKey, bool) {
	var bearer string
	if authorization := r.Header.Get("Authorization"); strings.HasPrefix(authorization, "Bearer ") {
		bearer = strings.TrimSpace(strings.TrimPrefix(authorization, "Bearer "))
	}
	apiKey := strings.TrimSpace(r.Header.Get("x-api-key"))
	if bearer != "" && apiKey != "" && bearer != apiKey {
		h.store.CreateSecurityEvent("auth_failed", h.clientIP.Resolve(r), r.UserAgent(), r.URL.Path, "conflicting authentication headers")
		h.writeError(w, protocol, http.StatusUnauthorized, "invalid_api_key", "Authorization 与 x-api-key 不一致", "")
		return store.AccessKey{}, false
	}
	secret := bearer
	if secret == "" {
		secret = apiKey
	}
	if secret == "" {
		h.store.CreateSecurityEvent("auth_failed", h.clientIP.Resolve(r), r.UserAgent(), r.URL.Path, "missing API key")
		h.writeError(w, protocol, http.StatusUnauthorized, "invalid_api_key", "缺少访问密钥", "")
		return store.AccessKey{}, false
	}
	key, err := h.store.AuthenticateAccessKey(secret)
	if err != nil {
		h.store.CreateSecurityEvent("auth_failed", h.clientIP.Resolve(r), r.UserAgent(), r.URL.Path, err.Error())
		h.writeError(w, protocol, http.StatusUnauthorized, "invalid_api_key", "访问密钥无效", "")
		return store.AccessKey{}, false
	}
	return key, true
}

func (h *Handler) finishError(w http.ResponseWriter, protocol, requestID string, started time.Time, status int, code, message string) {
	body := h.writeError(w, protocol, status, code, message, requestID)
	h.completeRequest(store.RequestResult{ID: requestID, Status: "failed", ResponseStatus: status, ResponseHeaders: marshalHeaders(w.Header()), ResponseBody: body, TotalMS: time.Since(started).Milliseconds(), ErrorMessage: message, CompletedAt: time.Now().UTC()})
}

func (h *Handler) writeError(w http.ResponseWriter, protocol string, status int, code, message, requestID string) []byte {
	var payload any
	if protocol == protocolMessages {
		payload = map[string]any{"type": "error", "error": map[string]string{"type": code, "message": message}, "request_id": requestID}
	} else {
		payload = map[string]any{"error": map[string]any{"message": message, "type": code, "code": code}, "request_id": requestID}
	}
	body, _ := json.Marshal(payload)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(body, '\n'))
	return append(body, '\n')
}

func (h *Handler) completeAttemptFailure(requestID string, id int64, started time.Time, diagnostics *store.AttemptDiagnostics, err error) {
	h.completeAttempt(requestID, store.AttemptResult{ID: id, Diagnostics: diagnostics, Status: "failed", TotalMS: time.Since(started).Milliseconds(), ErrorMessage: err.Error(), CompletedAt: time.Now().UTC()}, err)
}

func (h *Handler) updateKeyAfterError(route store.ResolvedRoute, status int, body []byte, headers http.Header) {
	if status == http.StatusUnauthorized {
		h.store.MarkUpstreamKeyRevision(route.Key.ID, route.Key.CredentialRevision, "auth_invalid", string(body), nil)
		return
	}
	if status == http.StatusPaymentRequired {
		code := extractErrorCode(body)
		if contains(route.Provider.QuotaCodes, code) {
			h.store.MarkUpstreamKeyRevision(route.Key.ID, route.Key.CredentialRevision, "quota_exhausted", code, nil)
		}
		return
	}
	if status != http.StatusTooManyRequests {
		return
	}
	code := extractErrorCode(body)
	if contains(route.Provider.QuotaCodes, code) {
		h.store.MarkUpstreamKeyRevision(route.Key.ID, route.Key.CredentialRevision, "quota_exhausted", code, nil)
		return
	}
	now := time.Now()
	recoverAt := now.Add(60 * time.Second)
	if retryAfter, ok := parseRetryAfter(headers.Get("Retry-After"), now); ok {
		recoverAt = retryAfter
	}
	h.store.MarkUpstreamKeyRevision(route.Key.ID, route.Key.CredentialRevision, "rate_limited", code, &recoverAt)
}

func parseRetryAfter(value string, now time.Time) (time.Time, bool) {
	if seconds, err := time.ParseDuration(value + "s"); err == nil && seconds >= 0 {
		return now.Add(seconds), true
	}
	parsed, err := http.ParseTime(value)
	if err != nil || parsed.Before(now) {
		return time.Time{}, false
	}
	return parsed, true
}

type requestMetadata struct {
	outputLimits  map[string]json.RawMessage
	Model         string
	Stream        bool
	Tools         bool
	ParallelTools bool
	Effort        string
}

func inspectRequest(body []byte, protocol string) (requestMetadata, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return requestMetadata{}, err
	}
	var result requestMetadata
	if err := json.Unmarshal(raw["model"], &result.Model); err != nil || result.Model == "" {
		return requestMetadata{}, errors.New("model 不能为空")
	}
	fields := []string{"max_tokens"}
	switch protocol {
	case protocolChat:
		fields = append(fields, "max_completion_tokens")
	case protocolResponses:
		fields = []string{"max_output_tokens"}
	}
	for _, field := range fields {
		if value := raw[field]; len(value) > 0 && string(value) != "null" {
			if result.outputLimits == nil {
				result.outputLimits = make(map[string]json.RawMessage)
			}
			result.outputLimits[field] = value
		}
	}
	_ = json.Unmarshal(raw["stream"], &result.Stream)
	var tools []json.RawMessage
	_ = json.Unmarshal(raw["tools"], &tools)
	result.Tools = len(tools) > 0
	_ = json.Unmarshal(raw["parallel_tool_calls"], &result.ParallelTools)
	if protocol == protocolResponses {
		var reasoning struct {
			Effort string `json:"effort"`
		}
		_ = json.Unmarshal(raw["reasoning"], &reasoning)
		result.Effort = reasoning.Effort
	} else if protocol == protocolMessages {
		var choice struct {
			Disable *bool `json:"disable_parallel_tool_use"`
		}
		if json.Unmarshal(raw["tool_choice"], &choice) == nil && choice.Disable != nil {
			result.ParallelTools = !*choice.Disable
		}
		var outputConfig struct {
			Effort string `json:"effort"`
		}
		_ = json.Unmarshal(raw["output_config"], &outputConfig)
		result.Effort = outputConfig.Effort
	} else {
		_ = json.Unmarshal(raw["reasoning_effort"], &result.Effort)
	}
	return result, nil
}

func rewriteModel(body []byte, model string) ([]byte, error) {
	var value map[string]json.RawMessage
	if err := json.Unmarshal(body, &value); err != nil {
		return nil, err
	}
	if value == nil {
		return body, nil
	}
	encoded, _ := json.Marshal(model)
	value["model"] = encoded
	return json.Marshal(value)
}

func rewriteGroqReasoning(body []byte, endpoint string) ([]byte, error) {
	target, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(target.Hostname(), "api.groq.com") {
		return body, nil
	}
	var value map[string]json.RawMessage
	if err := json.Unmarshal(body, &value); err != nil {
		return nil, err
	}
	var messages []map[string]json.RawMessage
	if err := json.Unmarshal(value["messages"], &messages); err != nil {
		return nil, err
	}
	changed := false
	for _, message := range messages {
		reasoning, ok := message["reasoning_content"]
		if !ok {
			continue
		}
		var role string
		if err := json.Unmarshal(message["role"], &role); err != nil {
			return nil, err
		}
		if role != "assistant" {
			continue
		}
		if _, exists := message["reasoning"]; !exists {
			message["reasoning"] = reasoning
		}
		delete(message, "reasoning_content")
		changed = true
	}
	if !changed {
		return body, nil
	}
	value["messages"], err = json.Marshal(messages)
	if err != nil {
		return nil, err
	}
	return json.Marshal(value)
}

func includeStreamUsage(body []byte) ([]byte, error) {
	var value map[string]json.RawMessage
	if err := json.Unmarshal(body, &value); err != nil {
		return nil, err
	}
	var options map[string]any
	if len(value["stream_options"]) > 0 {
		if err := json.Unmarshal(value["stream_options"], &options); err != nil {
			return nil, err
		}
	}
	if options == nil {
		options = make(map[string]any)
	}
	options["include_usage"] = true
	encoded, err := json.Marshal(options)
	if err != nil {
		return nil, err
	}
	value["stream_options"] = encoded
	return json.Marshal(value)
}

func applyProviderHeaders(header http.Header, provider store.Provider, secret string) {
	header.Del("Authorization")
	header.Del("x-api-key")
	switch provider.AuthType {
	case "bearer":
		header.Set("Authorization", "Bearer "+secret)
	case "x-api-key":
		header.Set("x-api-key", secret)
	case "custom":
		header.Set(provider.AuthHeader, secret)
	}
	for key, value := range provider.StaticHeaders {
		header.Set(key, value)
	}
}

func copyRequestHeaders(destination, source http.Header) {
	for key, values := range source {
		// 入站代理链描述客户端到网关的路径，不属于上游连接。
		name := strings.ToLower(key)
		if hopByHop(name) || name == "forwarded" || name == "x-real-ip" || name == "cdn-loop" ||
			strings.HasPrefix(name, "x-forwarded-") || strings.HasPrefix(name, "cf-") {
			continue
		}
		for _, value := range values {
			destination.Add(key, value)
		}
	}
	destination.Del("Content-Length")
	destination.Del("Accept-Encoding")
}

func stripSourceProtocolHeaders(header http.Header) {
	header.Del("anthropic-version")
	header.Del("anthropic-beta")
	header.Del("openai-beta")
	header.Del("openai-organization")
	header.Set("Content-Type", "application/json")
}

func copyResponseHeaders(destination, source http.Header) {
	for key, values := range source {
		if hopByHop(key) {
			continue
		}
		for _, value := range values {
			destination.Add(key, value)
		}
	}
}

func hopByHop(name string) bool {
	switch strings.ToLower(name) {
	case "connection", "keep-alive", "proxy-authenticate", "proxy-authorization", "te", "trailer", "transfer-encoding", "upgrade":
		return true
	default:
		return false
	}
}

func marshalHeaders(header http.Header) string {
	value, _ := json.Marshal(header)
	return string(value)
}

func extractErrorCode(body []byte) string {
	var payload struct {
		Error struct {
			Code string `json:"code"`
			Type string `json:"type"`
		} `json:"error"`
		Code string `json:"code"`
		Type string `json:"type"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return ""
	}
	for _, value := range []string{payload.Error.Code, payload.Error.Type, payload.Code, payload.Type} {
		if value != "" && value != "error" {
			return value
		}
	}
	return ""
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func shouldTryNextKey(status int) bool {
	return status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusPaymentRequired || status == http.StatusTooManyRequests
}

func skipCandidate(routes []store.ResolvedRoute, index int, candidateID int64) int {
	for index+1 < len(routes) && routes[index+1].CandidateID == candidateID {
		index++
	}
	return index
}

func readBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, error) {
	reader := http.MaxBytesReader(w, r.Body, limit)
	body, err := io.ReadAll(reader)
	if err != nil {
		http.Error(w, "request body exceeds configured limit", http.StatusRequestEntityTooLarge)
		return nil, err
	}
	return body, nil
}

const (
	protocolChat      = "chat_completions"
	protocolResponses = "responses"
	protocolMessages  = "messages"
)

func protocolFromPath(path string) string {
	if strings.HasSuffix(path, "/responses") {
		return protocolResponses
	}
	if strings.HasSuffix(path, "/messages") {
		return protocolMessages
	}
	return protocolChat
}

func prepareGenericRequest(body []byte, meta requestMetadata, source string, route store.ResolvedRoute, conversion *protocol.Conversion) ([]byte, []string, error) {
	for field, value := range meta.outputLimits {
		var n int
		if err := json.Unmarshal(value, &n); err != nil || n <= 0 || n > route.MaxOutputTokens {
			return nil, nil, fmt.Errorf("$.%s 必须是 1 至 %d 之间的整数", field, route.MaxOutputTokens)
		}
	}
	if source != route.UpstreamProtocol {
		return conversion.Request(body, source, route.UpstreamProtocol, route.UpstreamModel, route.DefaultMaxOutputTokens)
	}
	if source == protocol.Messages && len(meta.outputLimits) == 0 {
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(body, &raw); err != nil {
			return nil, nil, err
		}
		raw["max_tokens"] = json.RawMessage(fmt.Sprint(route.DefaultMaxOutputTokens))
		raw["model"], _ = json.Marshal(route.UpstreamModel)
		data, err := json.Marshal(raw)
		return data, nil, err
	}
	data, err := rewriteModel(body, route.UpstreamModel)
	return data, nil, err
}

func clientWantsStreamUsage(body []byte) bool {
	var payload struct {
		StreamOptions struct {
			IncludeUsage bool `json:"include_usage"`
		} `json:"stream_options"`
	}
	return json.Unmarshal(body, &payload) == nil && payload.StreamOptions.IncludeUsage
}
