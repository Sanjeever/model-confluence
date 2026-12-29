package gateway

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Sanjeever/model-confluence/internal/store"
)

type sessionIdentity struct {
	source, value string
}

// 仅关联客户端显式标识。观察会话不改变路由粘性，也不使用推导出的 OpenCode 标识。
func observedSession(headers http.Header, accessKeyID *int64) (string, string) {
	if accessKeyID == nil {
		return "", ""
	}
	for _, name := range []string{"X-Session-ID", "session_id", "conversation_id", "X-OpenCode-Session", "X-Claude-Code-Session-Id"} {
		value := strings.TrimSpace(headers.Get(name))
		if value == "" {
			continue
		}
		if len(value) > 512 {
			return "", ""
		}
		digest := sha256.Sum256([]byte(fmt.Sprintf("%d\x00%s\x00%s", *accessKeyID, name, value)))
		return fmt.Sprintf("%x", digest[:16]), name
	}
	return "", ""
}

func requestSession(headers http.Header) sessionIdentity {
	for _, name := range []string{"X-Session-ID", "session_id", "conversation_id"} {
		if v := strings.TrimSpace(headers.Get(name)); v != "" {
			return sessionIdentity{name, v}
		}
	}
	return sessionIdentity{}
}
func (s sessionIdentity) applies(route store.ResolvedRoute) bool {
	return s.source == "X-Session-ID" || route.Provider.Kind == store.ProviderCodexOAuth
}

type affinityKey struct {
	AccessKeyID, CandidateID, Revision int64
	Session                            sessionIdentity
	Protocol                           string
}
type affinityBinding struct {
	KeyID     int64
	ExpiresAt time.Time
}

func (h *Handler) affinityRoutes(routes []store.ResolvedRoute, session sessionIdentity, accessKeyID int64) {
	h.affinityMu.Lock()
	defer h.affinityMu.Unlock()
	for start := 0; start < len(routes); {
		end := start + 1
		for end < len(routes) && routes[end].CandidateID == routes[start].CandidateID {
			end++
		}
		route := routes[start]
		if !session.applies(route) {
			start = end
			continue
		}
		key := affinityKey{accessKeyID, route.CandidateID, route.CandidateRevision, session, route.UpstreamProtocol}
		binding := h.affinities[key]
		if time.Now().Before(binding.ExpiresAt) {
			group := routes[start:end]
			sort.SliceStable(group, func(i, j int) bool { return group[i].Key.ID == binding.KeyID && group[j].Key.ID != binding.KeyID })
		} else {
			delete(h.affinities, key)
		}
		start = end
	}
}

func (h *Handler) rememberAffinity(requestID string, session sessionIdentity, accessKeyID int64, routes []store.ResolvedRoute) {
	candidateID, keyID, err := h.store.SuccessfulRequestRoute(requestID)
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	if err != nil {
		slog.Error("读取会话路由结果失败", "request_id", requestID, "error", err)
		return
	}
	for _, route := range routes {
		if !session.applies(route) || route.CandidateID != candidateID || route.Key.ID != keyID {
			continue
		}
		h.affinityMu.Lock()
		defer h.affinityMu.Unlock()
		if h.affinities == nil {
			h.affinities = make(map[affinityKey]affinityBinding)
		}
		key := affinityKey{accessKeyID, candidateID, route.CandidateRevision, session, route.UpstreamProtocol}
		if _, exists := h.affinities[key]; !exists && len(h.affinities) >= 10000 {
			var oldest affinityKey
			var earliest time.Time
			for k, binding := range h.affinities {
				if !time.Now().Before(binding.ExpiresAt) {
					delete(h.affinities, k)
					continue
				}
				if earliest.IsZero() || binding.ExpiresAt.Before(earliest) {
					earliest = binding.ExpiresAt
					oldest = k
				}
			}
			if len(h.affinities) >= 10000 {
				delete(h.affinities, oldest)
			}
		}
		h.affinities[key] = affinityBinding{keyID, time.Now().Add(time.Hour)}
		return
	}
}

func (h *Handler) SessionAffinityEnabled() bool { return h.sessionAffinity }
