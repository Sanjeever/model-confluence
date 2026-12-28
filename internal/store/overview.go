package store

import "time"

type Overview struct {
	AccessKeys    int `json:"access_keys"`
	Providers     int `json:"providers"`
	VirtualModels int `json:"virtual_models"`
	// 至少有一把已启用且未过期的访问密钥。
	HasAccess bool `json:"has_access"`
	// 至少有一个已启用且配有凭据的供应商。
	HasProvider bool `json:"has_provider"`
	// 至少有一条已启用且配置了候选的路由，不代表上游可用。
	HasRoute bool `json:"has_route"`
}

func (s *Store) Overview() (Overview, error) {
	var result Overview
	now := formatTime(time.Now())
	err := s.db.QueryRow(`
SELECT
  (SELECT COUNT(*) FROM access_keys WHERE archived_at IS NULL),
  (SELECT COUNT(*) FROM providers WHERE archived_at IS NULL),
  (SELECT COUNT(*) FROM virtual_models WHERE archived_at IS NULL),
  EXISTS(SELECT 1 FROM access_keys WHERE archived_at IS NULL AND enabled = 1 AND (expires_at IS NULL OR expires_at > ?)),
  EXISTS(SELECT 1 FROM providers p JOIN upstream_keys k ON k.provider_id = p.id
    WHERE p.archived_at IS NULL AND p.enabled = 1 AND k.archived_at IS NULL AND k.enabled = 1 AND (k.expires_at IS NULL OR k.expires_at > ?)),
  EXISTS(SELECT 1 FROM virtual_models m JOIN model_candidates c ON c.virtual_model_id = m.id
    WHERE m.archived_at IS NULL AND m.enabled = 1 AND c.archived_at IS NULL AND c.enabled = 1)
`, now, now).Scan(&result.AccessKeys, &result.Providers, &result.VirtualModels, &result.HasAccess, &result.HasProvider, &result.HasRoute)
	return result, err
}
