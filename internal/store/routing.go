package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/Sanjeever/model-confluence/internal/protocol"
)

var ErrNoRoute = errors.New("no eligible route")

type RoutingRequirements struct {
	VirtualModel     string `json:"virtual_model"`
	Protocol         string `json:"protocol"`
	Stream           bool   `json:"stream"`
	Tools            bool   `json:"tools"`
	ParallelTools    bool   `json:"parallel_tools"`
	Effort           string `json:"effort"`
	CandidateID      int64  `json:"candidate_id"`
	UpstreamProtocol string `json:"upstream_protocol"`
}

const RouteAvailable = "available"

type ResolvedRoute struct {
	SkipCode               string
	SkipStatus             string
	Mismatches             []ProtocolMismatch
	SkipReason             string
	VirtualModel           string
	CandidateID            int64
	CandidateRevision      int64
	UpstreamModel          string
	DefaultMaxOutputTokens int
	MaxOutputTokens        int
	UpstreamProtocol       string
	UpstreamEndpoint       string
	Provider               Provider
	Key                    UpstreamKey
	ProtocolConfig         CandidateProtocol
}

func (s *Store) ResolveRoutes(requirements RoutingRequirements) ([]ResolvedRoute, error) {
	routes, _, err := s.ResolveRoutesExplained(requirements)
	return routes, err
}

type ProtocolMismatch struct {
	Protocol string   `json:"protocol"`
	Codes    []string `json:"codes"`
}
type RouteDecision struct {
	ReasonCode   string             `json:"reason_code,omitempty"`
	ReasonStatus string             `json:"reason_status,omitempty"`
	Mismatches   []ProtocolMismatch `json:"mismatches,omitempty"`
	CandidateID  int64              `json:"candidate_id"`
	Revision     int64              `json:"revision"`
	Provider     string             `json:"provider"`
	Model        string             `json:"model"`
	Protocol     string             `json:"protocol"`
	KeyID        int64              `json:"key_id"`
	KeyName      string             `json:"key_name"`
	Reason       string             `json:"reason"`
	RecoverAt    *time.Time         `json:"recover_at,omitempty"`
}

func (s *Store) ResolveRoutesExplained(requirements RoutingRequirements) ([]ResolvedRoute, []RouteDecision, error) {
	templates, err := s.cachedRouteTemplates(requirements)
	if err != nil {
		return nil, nil, err
	}
	routes := make([]ResolvedRoute, 0, len(templates))
	decisions := make([]RouteDecision, 0, len(templates))
	for _, route := range templates {
		d := RouteDecision{CandidateID: route.CandidateID, Revision: route.CandidateRevision, Provider: route.Provider.Name, Model: route.UpstreamModel, Protocol: route.UpstreamProtocol, KeyID: route.Key.ID, KeyName: route.Key.Name, Reason: route.SkipReason, ReasonCode: route.SkipCode, ReasonStatus: route.SkipStatus, Mismatches: route.Mismatches, RecoverAt: route.Key.RecoverAt}
		if d.ReasonCode != "" {
			decisions = append(decisions, d)
			continue
		}
		if !KeyAvailable(route.Key) {
			d.ReasonCode = "key_unavailable"
			d.ReasonStatus = route.Key.RuntimeStatus
			d.Reason = "密钥不可用：" + route.Key.RuntimeStatus
			if !route.Key.Enabled {
				d.ReasonCode = "key_disabled"
				d.Reason = "密钥已停用"
			} else if route.Key.ExpiresAt != nil && time.Now().After(*route.Key.ExpiresAt) {
				d.ReasonCode = "key_expired"
				d.Reason = "密钥已过期"
			}
			decisions = append(decisions, d)
			continue
		}
		if route.UpstreamProtocol == protocol.Antigravity {
			available, err := s.antigravityModelAvailable(route.Key.ID, route.Key.CredentialRevision, route.UpstreamModel)
			if err != nil {
				return nil, nil, err
			}
			if !available {
				d.ReasonCode = "model_cooldown"
				d.Reason = "账号在此模型上冷却中"
				decisions = append(decisions, d)
				continue
			}
		}
		d.ReasonCode = RouteAvailable
		d.Reason = "可用"
		decisions = append(decisions, d)
		routes = append(routes, route)
	}
	if len(routes) == 0 {
		return nil, decisions, ErrNoRoute
	}
	return routes, decisions, nil
}

func (s *Store) cachedRouteTemplates(requirements RoutingRequirements) ([]ResolvedRoute, error) {
	s.configMu.RLock()
	routes, ok := s.routeCache[requirements]
	s.configMu.RUnlock()
	if ok {
		return routes, nil
	}
	s.routeLoadMu.Lock()
	defer s.routeLoadMu.Unlock()
	s.configMu.RLock()
	routes, ok = s.routeCache[requirements]
	version := s.configVersion
	s.configMu.RUnlock()
	if ok {
		return routes, nil
	}
	routes, err := s.loadRouteTemplates(requirements)
	if err != nil {
		return nil, err
	}
	s.configMu.Lock()
	if version == s.configVersion {
		s.routeCache[requirements] = routes
	}
	s.configMu.Unlock()
	return routes, nil
}

func (s *Store) loadRouteTemplates(requirements RoutingRequirements) ([]ResolvedRoute, error) {
	var modelID int64
	var enabled bool
	err := s.db.QueryRow(`SELECT id, enabled FROM virtual_models WHERE name = ? AND archived_at IS NULL`, requirements.VirtualModel).Scan(&modelID, &enabled)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return []ResolvedRoute{{SkipCode: "model_disabled", SkipReason: "虚拟模型已停用"}}, nil
	}
	candidates, err := s.modelCandidates(modelID)
	if err != nil {
		return nil, err
	}
	var routes []ResolvedRoute
	for _, candidate := range candidates {
		if requirements.CandidateID != 0 && candidate.ID != requirements.CandidateID {
			continue
		}
		blocked := ResolvedRoute{CandidateID: candidate.ID, CandidateRevision: candidate.ConfigRevision, UpstreamModel: candidate.UpstreamModel, Provider: Provider{Name: candidate.ProviderName}}
		if !candidate.Enabled || candidate.RuntimeStatus != "available" {
			blocked.SkipCode = "candidate_unavailable"
			blocked.SkipStatus = candidate.RuntimeStatus
			blocked.SkipReason = "候选不可用：" + candidate.RuntimeStatus
			if !candidate.Enabled {
				blocked.SkipCode = "candidate_disabled"
				blocked.SkipReason = "候选已停用"
			}
			routes = append(routes, blocked)
			continue
		}
		protocol, ok := chooseProtocol(candidate.Protocols, requirements)
		if !ok {
			reasons := []string{}
			for _, p := range candidate.Protocols {
				var messages, codes []string
				for _, mismatch := range protocolMismatch(p, requirements) {
					messages = append(messages, mismatch.message)
					codes = append(codes, mismatch.code)
				}
				blocked.Mismatches = append(blocked.Mismatches, ProtocolMismatch{Protocol: p.Protocol, Codes: codes})
				reasons = append(reasons, p.Protocol+": "+strings.Join(messages, "、"))
			}
			blocked.SkipCode = "no_protocol"
			blocked.SkipReason = "没有合格协议入口"
			if len(reasons) > 0 {
				blocked.SkipReason += "（" + strings.Join(reasons, "；") + "）"
			}
			routes = append(routes, blocked)
			continue
		}
		provider, err := s.providerByID(candidate.ProviderID, true)
		if err != nil {
			return nil, err
		}
		if !provider.Enabled {
			blocked.SkipCode = "provider_disabled"
			blocked.SkipReason = "供应商已停用"
			routes = append(routes, blocked)
			continue
		}
		endpoint := provider.Endpoints[protocol.Protocol]
		if endpoint == "" {
			blocked.SkipCode = "missing_endpoint"
			blocked.SkipReason = "未配置上游协议端点"
			routes = append(routes, blocked)
			continue
		}
		sortKeysByUsage(provider.Keys)
		if len(provider.Keys) == 0 {
			blocked.SkipCode = "missing_keys"
			blocked.SkipReason = "没有上游密钥或账号"
			routes = append(routes, blocked)
		}
		for _, key := range provider.Keys {
			routes = append(routes, ResolvedRoute{
				VirtualModel: requirements.VirtualModel, CandidateID: candidate.ID, CandidateRevision: candidate.ConfigRevision, UpstreamModel: candidate.UpstreamModel, DefaultMaxOutputTokens: candidate.DefaultMaxOutputTokens, MaxOutputTokens: candidate.MaxOutputTokens,
				UpstreamProtocol: protocol.Protocol, UpstreamEndpoint: endpoint, Provider: provider, Key: key, ProtocolConfig: protocol,
			})
		}
	}
	return routes, nil
}

func chooseProtocol(protocols []CandidateProtocol, requirements RoutingRequirements) (CandidateProtocol, bool) {
	eligible := make([]CandidateProtocol, 0, len(protocols))
	for _, protocol := range protocols {
		if len(protocolMismatch(protocol, requirements)) > 0 {
			continue
		}
		eligible = append(eligible, protocol)
	}
	for _, protocol := range eligible {
		if protocol.Protocol == requirements.Protocol {
			return protocol, true
		}
	}
	if len(eligible) > 0 {
		return eligible[0], true
	}
	return CandidateProtocol{}, false
}

type mismatchReason struct{ code, message string }

func protocolMismatch(p CandidateProtocol, r RoutingRequirements) []mismatchReason {
	var reasons []mismatchReason
	if r.UpstreamProtocol != "" && p.Protocol != r.UpstreamProtocol {
		reasons = append(reasons, mismatchReason{"wrong_protocol", "不是指定上游协议"})
	}
	if r.Stream && !p.SupportsStream {
		reasons = append(reasons, mismatchReason{"no_stream", "不支持流式"})
	}
	if r.Tools && !p.SupportsTools {
		reasons = append(reasons, mismatchReason{"no_tools", "不支持工具"})
	}
	if r.ParallelTools && !p.SupportsParallelTools {
		reasons = append(reasons, mismatchReason{"no_parallel", "不支持并行工具"})
	}
	if r.Effort != "" && p.Protocol == protocol.Antigravity {
		reasons = append(reasons, mismatchReason{"no_effort", "Antigravity 尚不支持显式推理强度"})
	}
	return reasons
}

// ProviderByID 返回供应商完整配置，包含密钥明文，供网关侧管理探测使用。
func (s *Store) ProviderByID(id int64) (Provider, error) {
	return s.providerByID(id, true)
}

func (s *Store) providerByID(id int64, includeSecrets bool) (Provider, error) {
	var provider Provider
	var staticHeadersJSON, quotaCodesJSON, createdAt string
	err := s.db.QueryRow(`SELECT id, name, enabled, kind, auth_type, COALESCE(auth_header, ''), static_headers_json, quota_codes_json, created_at FROM providers WHERE id = ? AND archived_at IS NULL`, id).Scan(&provider.ID, &provider.Name, &provider.Enabled, &provider.Kind, &provider.AuthType, &provider.AuthHeader, &staticHeadersJSON, &quotaCodesJSON, &createdAt)
	if err != nil {
		return Provider{}, err
	}
	if err := json.Unmarshal([]byte(staticHeadersJSON), &provider.StaticHeaders); err != nil {
		return Provider{}, err
	}
	if err := json.Unmarshal([]byte(quotaCodesJSON), &provider.QuotaCodes); err != nil {
		return Provider{}, err
	}
	provider.CreatedAt, err = time.Parse(timestampLayout, createdAt)
	if err != nil {
		return Provider{}, err
	}
	provider.Endpoints, err = s.providerEndpoints(provider.ID)
	if err != nil {
		return Provider{}, err
	}
	provider.Keys, err = s.providerKeys(provider.ID, includeSecrets)
	return provider, err
}

// KeyAvailable 判断上游密钥当前是否可用于路由。
func KeyAvailable(key UpstreamKey) bool {
	if !key.Enabled || key.RuntimeStatus == "auth_invalid" || key.RuntimeStatus == "quota_exhausted" && (key.RecoverAt == nil || time.Now().Before(*key.RecoverAt)) {
		return false
	}
	if key.ExpiresAt != nil && time.Now().After(*key.ExpiresAt) {
		return false
	}
	if key.RuntimeStatus == "rate_limited" && key.RecoverAt != nil && time.Now().Before(*key.RecoverAt) {
		return false
	}
	return true
}

func (s *Store) MarkUpstreamKey(id int64, status, reason string, recoverAt *time.Time) error {
	var recover any
	if recoverAt != nil {
		recover = formatTime(*recoverAt)
	}
	_, err := s.db.Exec(`UPDATE upstream_keys SET runtime_status = ?, runtime_reason = ?, recover_at = ?, updated_at = ? WHERE id = ? AND archived_at IS NULL`, status, nullableString(reason), recover, formatTime(time.Now()), id)
	if err == nil {
		s.invalidateConfig()
	}
	return err
}

// ResetUpstreamKeyRuntime 清除上游密钥的运行状态，不改变管理员启用状态或密钥原文。
func (s *Store) ResetUpstreamKeyRuntime(id int64) error {
	result, err := s.db.Exec(`UPDATE upstream_keys SET runtime_status = 'available', runtime_reason = NULL, recover_at = NULL, credential_revision = credential_revision + 1, updated_at = ? WHERE id = ? AND archived_at IS NULL AND NOT ((auth_json != '' OR EXISTS (SELECT 1 FROM antigravity_credentials c WHERE c.upstream_key_id = upstream_keys.id)) AND runtime_status = 'auth_invalid')`, formatTime(time.Now()), id)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	s.invalidateConfig()
	return nil
}

func (s *Store) MarkModelCandidate(id, revision int64, status, reason string) error {
	result, err := s.db.Exec(`UPDATE model_candidates SET runtime_status = ?, runtime_reason = ?, updated_at = ? WHERE id = ? AND config_revision = ?`, status, nullableString(reason), formatTime(time.Now()), id, revision)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows > 0 {
		s.invalidateConfig()
	}
	return nil
}

func (s *Store) TouchUpstreamKey(id int64) error {
	now := time.Now().UTC()
	return s.touchConfig("upstream_key", id, now, func() error {
		_, err := s.db.Exec(`UPDATE upstream_keys SET last_used_at = ? WHERE id = ?`, formatTime(now), id)
		if err == nil {
			s.invalidateRoutes()
		}
		return err
	})
}

func (s *Store) EnabledModelNames() ([]string, error) {
	s.configMu.RLock()
	names := s.modelNamesCache
	ok := s.modelNamesCached
	s.configMu.RUnlock()
	if ok {
		return names, nil
	}
	s.routeLoadMu.Lock()
	defer s.routeLoadMu.Unlock()
	s.configMu.RLock()
	names = s.modelNamesCache
	ok = s.modelNamesCached
	version := s.configVersion
	s.configMu.RUnlock()
	if ok {
		return names, nil
	}
	names, err := s.loadEnabledModelNames()
	if err != nil {
		return nil, err
	}
	s.configMu.Lock()
	if version == s.configVersion {
		s.modelNamesCache = names
		s.modelNamesCached = true
	}
	s.configMu.Unlock()
	return names, nil
}

func (s *Store) loadEnabledModelNames() ([]string, error) {
	rows, err := s.db.Query(`SELECT name FROM virtual_models WHERE enabled = 1 AND archived_at IS NULL ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

// sortKeysByUsage 将同一候选内的密钥按最近使用时间轮询排序：
// 最久未使用（含从未使用）的密钥排前，时间相同则保持原有 position 顺序。
func sortKeysByUsage(keys []UpstreamKey) {
	sort.SliceStable(keys, func(i, j int) bool {
		a, b := keys[i].LastUsedAt, keys[j].LastUsedAt
		if a == nil {
			return b != nil
		}
		return b != nil && a.Before(*b)
	})
}
