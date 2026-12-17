package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Sanjeever/model-confluence/internal/antigravity"
	"github.com/Sanjeever/model-confluence/internal/apperr"
	"github.com/Sanjeever/model-confluence/internal/codex"
	"github.com/Sanjeever/model-confluence/internal/protocol"
)

const (
	ProviderGeneric          = "generic"
	ProviderCodexOAuth       = "codex_oauth"
	ProviderAntigravityOAuth = "antigravity_oauth"
)

var ErrProviderInUse = errors.New("provider is used by model routes")

type Provider struct {
	Kind          string            `json:"kind"`
	ID            int64             `json:"id"`
	Name          string            `json:"name"`
	Enabled       bool              `json:"enabled"`
	AuthType      string            `json:"auth_type"`
	AuthHeader    string            `json:"auth_header,omitempty"`
	StaticHeaders map[string]string `json:"static_headers"`
	QuotaCodes    []string          `json:"quota_codes"`
	Endpoints     map[string]string `json:"endpoints"`
	Keys          []UpstreamKey     `json:"keys"`
	CreatedAt     time.Time         `json:"created_at"`
}

type ProviderPage struct {
	Items    []Provider `json:"items"`
	Total    int        `json:"total"`
	Page     int        `json:"page"`
	PageSize int        `json:"page_size"`
}

type ProviderOption struct {
	Kind      string            `json:"kind"`
	ID        int64             `json:"id"`
	Name      string            `json:"name"`
	Enabled   bool              `json:"enabled"`
	Endpoints map[string]string `json:"endpoints"`
}

type UpstreamKey struct {
	AntigravityIdentity  *antigravity.Identity `json:"antigravity_identity,omitempty"`
	FileName             string                `json:"file_name,omitempty"`
	OAuthIdentity        *codex.Identity       `json:"oauth_identity,omitempty"`
	AccessTokenExpiresAt *time.Time            `json:"access_token_expires_at,omitempty"`
	LastRefresh          *time.Time            `json:"last_refresh,omitempty"`
	CredentialRevision   int64                 `json:"-"`
	ID                   int64                 `json:"id"`
	Name                 string                `json:"name"`
	Secret               string                `json:"secret,omitempty"`
	SecretHint           string                `json:"secret_hint"`
	Position             int                   `json:"position"`
	Enabled              bool                  `json:"enabled"`
	ExpiresAt            *time.Time            `json:"expires_at"`
	RuntimeStatus        string                `json:"runtime_status"`
	RuntimeReason        string                `json:"runtime_reason,omitempty"`
	RecoverAt            *time.Time            `json:"recover_at"`
	LastUsedAt           *time.Time            `json:"last_used_at"`
}

type CreateProviderInput struct {
	Kind          string `json:"kind"`
	Name          string
	AuthType      string
	AuthHeader    string
	StaticHeaders map[string]string
	QuotaCodes    []string
	Endpoints     map[string]string
	Keys          []CreateUpstreamKeyInput
}

type CreateUpstreamKeyInput struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	Secret    string     `json:"secret"`
	ExpiresAt *time.Time `json:"expires_at"`
	Enabled   *bool      `json:"enabled"`
}

func (s *Store) GetProvider(id int64) (Provider, error) {
	provider, err := scanProvider(s.db.QueryRow(`SELECT id, name, enabled, kind, auth_type, COALESCE(auth_header, ''), static_headers_json, quota_codes_json, created_at FROM providers WHERE id = ? AND archived_at IS NULL`, id))
	if err != nil {
		return Provider{}, err
	}
	providers := []Provider{provider}
	if err := s.hydrateProviders(providers, true); err != nil {
		return Provider{}, err
	}
	return providers[0], nil
}

func (s *Store) ListProviders() ([]Provider, error) {
	rows, err := s.db.Query(`SELECT id, name, enabled, kind, auth_type, COALESCE(auth_header, ''), static_headers_json, quota_codes_json, created_at FROM providers WHERE archived_at IS NULL ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	providers := make([]Provider, 0)
	for rows.Next() {
		provider, err := scanProvider(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		providers = append(providers, provider)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if err := s.hydrateProviders(providers, true); err != nil {
		return nil, err
	}
	return providers, nil
}

func (s *Store) ListProvidersPage(page, pageSize int, name, authType string, enabled *bool) (ProviderPage, error) {
	where := "archived_at IS NULL"
	args := []any{}
	if name != "" {
		where += " AND instr(name, ?) > 0"
		args = append(args, name)
	}
	if authType != "" {
		where += " AND auth_type = ?"
		args = append(args, authType)
	}
	if enabled != nil {
		where += " AND enabled = ?"
		args = append(args, *enabled)
	}

	var total int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM providers WHERE "+where, args...).Scan(&total); err != nil {
		return ProviderPage{}, err
	}
	listArgs := append([]any(nil), args...)
	listArgs = append(listArgs, pageSize, (page-1)*pageSize)
	rows, err := s.db.Query(`SELECT id, name, enabled, kind, auth_type, COALESCE(auth_header, ''), static_headers_json, quota_codes_json, created_at FROM providers WHERE `+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return ProviderPage{}, err
	}
	providers := make([]Provider, 0)
	for rows.Next() {
		provider, err := scanProvider(rows)
		if err != nil {
			rows.Close()
			return ProviderPage{}, err
		}
		providers = append(providers, provider)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ProviderPage{}, err
	}
	rows.Close()
	if err := s.hydrateProviders(providers, true); err != nil {
		return ProviderPage{}, err
	}
	return ProviderPage{Items: providers, Total: total, Page: page, PageSize: pageSize}, nil
}

func (s *Store) ListProviderOptions() ([]ProviderOption, error) {
	rows, err := s.db.Query(`SELECT id, name, enabled, kind FROM providers WHERE archived_at IS NULL ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	options := make([]ProviderOption, 0)
	for rows.Next() {
		var option ProviderOption
		if err := rows.Scan(&option.ID, &option.Name, &option.Enabled, &option.Kind); err != nil {
			rows.Close()
			return nil, err
		}
		options = append(options, option)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	ids := make([]int64, len(options))
	byID := make(map[int64]int, len(options))
	for index := range options {
		ids[index] = options[index].ID
		byID[options[index].ID] = index
		options[index].Endpoints = make(map[string]string)
	}
	if len(ids) == 0 {
		return options, nil
	}
	placeholders, args := idQuery(ids)
	endpointRows, err := s.db.Query(`SELECT provider_id, protocol, url FROM provider_endpoints WHERE provider_id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer endpointRows.Close()
	for endpointRows.Next() {
		var providerID int64
		var protocol, url string
		if err := endpointRows.Scan(&providerID, &protocol, &url); err != nil {
			return nil, err
		}
		options[byID[providerID]].Endpoints[protocol] = url
	}
	return options, endpointRows.Err()
}

func scanProvider(row rowScanner) (Provider, error) {
	var provider Provider
	var staticHeadersJSON, quotaCodesJSON, createdAt string
	if err := row.Scan(&provider.ID, &provider.Name, &provider.Enabled, &provider.Kind, &provider.AuthType, &provider.AuthHeader, &staticHeadersJSON, &quotaCodesJSON, &createdAt); err != nil {
		return Provider{}, err
	}
	if err := json.Unmarshal([]byte(staticHeadersJSON), &provider.StaticHeaders); err != nil {
		return Provider{}, err
	}
	if err := json.Unmarshal([]byte(quotaCodesJSON), &provider.QuotaCodes); err != nil {
		return Provider{}, err
	}
	var err error
	provider.CreatedAt, err = time.Parse(timestampLayout, createdAt)
	if err != nil {
		return Provider{}, err
	}
	provider.Endpoints = make(map[string]string)
	provider.Keys = []UpstreamKey{}
	return provider, nil
}

func (s *Store) hydrateProviders(providers []Provider, includeSecrets bool) error {
	if len(providers) == 0 {
		return nil
	}
	ids := make([]int64, len(providers))
	byID := make(map[int64]int, len(providers))
	for index := range providers {
		ids[index] = providers[index].ID
		byID[providers[index].ID] = index
	}
	placeholders, args := idQuery(ids)
	endpointRows, err := s.db.Query(`SELECT provider_id, protocol, url FROM provider_endpoints WHERE provider_id IN (`+placeholders+`)`, args...)
	if err != nil {
		return err
	}
	for endpointRows.Next() {
		var providerID int64
		var protocol, url string
		if err := endpointRows.Scan(&providerID, &protocol, &url); err != nil {
			endpointRows.Close()
			return err
		}
		providers[byID[providerID]].Endpoints[protocol] = url
	}
	if err := endpointRows.Err(); err != nil {
		endpointRows.Close()
		return err
	}
	endpointRows.Close()
	keyRows, err := s.db.Query(`SELECT provider_id, id, COALESCE(name, ''), secret, position, enabled, expires_at, runtime_status, COALESCE(runtime_reason, ''), recover_at, last_used_at, auth_json, file_name, access_token_expires_at, credential_revision, (SELECT identity_json FROM antigravity_credentials c WHERE c.upstream_key_id = upstream_keys.id) FROM upstream_keys WHERE provider_id IN (`+placeholders+`) AND archived_at IS NULL ORDER BY provider_id, position`, args...)
	if err != nil {
		return err
	}
	defer keyRows.Close()
	for keyRows.Next() {
		var providerID int64
		key, err := scanUpstreamKey(keyRows, &providerID, includeSecrets)
		if err != nil {
			return err
		}
		providers[byID[providerID]].Keys = append(providers[byID[providerID]].Keys, key)
	}
	return keyRows.Err()
}

func idQuery[T int64 | string](ids []T) (string, []any) {
	args := make([]any, len(ids))
	for index, id := range ids {
		args[index] = id
	}
	return strings.TrimSuffix(strings.Repeat("?,", len(ids)), ","), args
}

func (s *Store) CreateProvider(input CreateProviderInput) (Provider, error) {
	if err := normalizeProvider(&input); err != nil {
		return Provider{}, err
	}
	staticHeaders, err := json.Marshal(input.StaticHeaders)
	if err != nil {
		return Provider{}, err
	}
	quotaCodes, err := json.Marshal(input.QuotaCodes)
	if err != nil {
		return Provider{}, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return Provider{}, err
	}
	defer tx.Rollback()
	now := time.Now().UTC()
	if _, err := tx.Exec(`UPDATE providers SET name = name || '#archived-' || id, updated_at = ? WHERE name = ? AND archived_at IS NOT NULL`, formatTime(now), input.Name); err != nil {
		return Provider{}, err
	}
	result, err := tx.Exec(`INSERT INTO providers (name, kind, enabled, auth_type, auth_header, static_headers_json, quota_codes_json, created_at, updated_at) VALUES (?, ?, 1, ?, ?, ?, ?, ?, ?)`, input.Name, input.Kind, input.AuthType, nullableString(input.AuthHeader), string(staticHeaders), string(quotaCodes), formatTime(now), formatTime(now))
	if err != nil {
		return Provider{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Provider{}, err
	}
	for protocol, url := range input.Endpoints {
		if _, err := tx.Exec(`INSERT INTO provider_endpoints (provider_id, protocol, url) VALUES (?, ?, ?)`, id, protocol, url); err != nil {
			return Provider{}, err
		}
	}
	for position, key := range input.Keys {
		var expiresAt any
		if key.ExpiresAt != nil {
			expiresAt = formatTime(*key.ExpiresAt)
		}
		if _, err := tx.Exec(`INSERT INTO upstream_keys (provider_id, name, secret, position, enabled, expires_at, created_at, updated_at) VALUES (?, ?, ?, ?, 1, ?, ?, ?)`, id, nullableString(key.Name), key.Secret, position, expiresAt, formatTime(now), formatTime(now)); err != nil {
			return Provider{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Provider{}, err
	}
	s.invalidateConfig()
	return Provider{ID: id, Kind: input.Kind, Name: input.Name, Enabled: true, AuthType: input.AuthType, AuthHeader: input.AuthHeader, StaticHeaders: input.StaticHeaders, QuotaCodes: input.QuotaCodes, Endpoints: input.Endpoints, CreatedAt: now}, nil
}

func (s *Store) SetProviderEnabled(id int64, enabled bool) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`UPDATE providers SET enabled = ?, updated_at = ? WHERE id = ? AND archived_at IS NULL`, enabled, formatTime(time.Now()), id)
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
	if _, err := tx.Exec(`UPDATE upstream_keys SET credential_revision = credential_revision + 1 WHERE provider_id = ? AND archived_at IS NULL`, id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.invalidateConfig()
	return nil
}

func (s *Store) UpdateProvider(id int64, input CreateProviderInput) error {
	if err := normalizeProvider(&input); err != nil {
		return err
	}
	staticHeaders, err := json.Marshal(input.StaticHeaders)
	if err != nil {
		return err
	}
	quotaCodes, err := json.Marshal(input.QuotaCodes)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var kind string
	if err := tx.QueryRow(`SELECT kind FROM providers WHERE id = ? AND archived_at IS NULL`, id).Scan(&kind); err != nil {
		return err
	}
	if kind != input.Kind {
		return apperr.New("immutable_provider_type", "供应商类型不能修改")
	}
	now := formatTime(time.Now())
	if _, err := tx.Exec(`UPDATE providers SET name = name || '#archived-' || id, updated_at = ? WHERE name = ? AND archived_at IS NOT NULL`, now, input.Name); err != nil {
		return err
	}
	result, err := tx.Exec(`UPDATE providers SET name = ?, auth_type = ?, auth_header = ?, static_headers_json = ?, quota_codes_json = ?, updated_at = ? WHERE id = ? AND archived_at IS NULL`, input.Name, input.AuthType, nullableString(input.AuthHeader), string(staticHeaders), string(quotaCodes), now, id)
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
	usedProtocols, err := providerUsedProtocols(tx, id)
	if err != nil {
		return err
	}
	for protocol := range usedProtocols {
		if input.Endpoints[protocol] == "" {
			return apperr.Wrap("endpoint_used", fmt.Errorf("供应商协议端点 %s 仍被模型路由使用", protocol), map[string]string{"protocol": protocol})
		}
	}
	if _, err := tx.Exec(`DELETE FROM provider_endpoints WHERE provider_id = ?`, id); err != nil {
		return err
	}
	for protocol, endpoint := range input.Endpoints {
		if _, err := tx.Exec(`INSERT INTO provider_endpoints (provider_id, protocol, url) VALUES (?, ?, ?)`, id, protocol, endpoint); err != nil {
			return err
		}
	}
	if kind == ProviderCodexOAuth || kind == ProviderAntigravityOAuth {
		if _, err := tx.Exec(`UPDATE upstream_keys SET credential_revision = credential_revision + 1 WHERE provider_id = ? AND archived_at IS NULL`, id); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		s.invalidateConfig()
		return nil
	}
	existing, err := providerKeyIDs(tx, id)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE upstream_keys SET position = -id WHERE provider_id = ?`, id); err != nil {
		return err
	}
	for position, key := range input.Keys {
		expiresAt := nullableTime(key.ExpiresAt)
		enabled := optionalBool(key.Enabled, true)
		if key.ID == 0 {
			if _, err := tx.Exec(`INSERT INTO upstream_keys (provider_id, name, secret, position, enabled, expires_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, nullableString(key.Name), key.Secret, position, enabled, expiresAt, now, now); err != nil {
				return err
			}
			continue
		}
		if _, ok := existing[key.ID]; !ok {
			return sql.ErrNoRows
		}
		if key.Secret == "" {
			_, err = tx.Exec(`UPDATE upstream_keys SET name = ?, position = ?, enabled = ?, expires_at = ?, credential_revision = credential_revision + 1, updated_at = ? WHERE id = ?`, nullableString(key.Name), position, enabled, expiresAt, now, key.ID)
		} else {
			_, err = tx.Exec(`UPDATE upstream_keys SET name = ?, secret = ?, position = ?, enabled = ?, expires_at = ?, runtime_status = 'available', runtime_reason = NULL, recover_at = NULL, credential_revision = credential_revision + 1, updated_at = ? WHERE id = ?`, nullableString(key.Name), key.Secret, position, enabled, expiresAt, now, key.ID)
		}
		if err != nil {
			return err
		}
		delete(existing, key.ID)
	}
	for keyID := range existing {
		var references int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM attempts WHERE upstream_key_id = ?`, keyID).Scan(&references); err != nil {
			return err
		}
		if references > 0 {
			_, err = tx.Exec(`UPDATE upstream_keys SET enabled = 0, archived_at = ?, updated_at = ? WHERE id = ?`, now, now, keyID)
		} else {
			_, err = tx.Exec(`DELETE FROM upstream_keys WHERE id = ?`, keyID)
		}
		if err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.invalidateConfig()
	return nil
}

func providerUsedProtocols(tx *sql.Tx, providerID int64) (map[string]struct{}, error) {
	rows, err := tx.Query(`SELECT DISTINCT cp.protocol FROM model_candidates c JOIN candidate_protocols cp ON cp.candidate_id = c.id JOIN virtual_models m ON m.id = c.virtual_model_id WHERE c.provider_id = ? AND c.archived_at IS NULL AND m.archived_at IS NULL`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]struct{})
	for rows.Next() {
		var protocol string
		if err := rows.Scan(&protocol); err != nil {
			return nil, err
		}
		result[protocol] = struct{}{}
	}
	return result, rows.Err()
}

func (s *Store) DeleteProvider(id int64) (DeleteResult, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return DeleteResult{}, err
	}
	defer tx.Rollback()
	var exists, activeCandidates, allCandidates, attempts int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM providers WHERE id = ? AND archived_at IS NULL`, id).Scan(&exists); err != nil {
		return DeleteResult{}, err
	}
	if exists == 0 {
		return DeleteResult{}, sql.ErrNoRows
	}
	if err := tx.QueryRow(`SELECT COUNT(*) FROM model_candidates c JOIN virtual_models m ON m.id = c.virtual_model_id WHERE c.provider_id = ? AND c.archived_at IS NULL AND m.archived_at IS NULL`, id).Scan(&activeCandidates); err != nil {
		return DeleteResult{}, err
	}
	if activeCandidates > 0 {
		return DeleteResult{}, ErrProviderInUse
	}
	if err := tx.QueryRow(`SELECT COUNT(*) FROM model_candidates WHERE provider_id = ?`, id).Scan(&allCandidates); err != nil {
		return DeleteResult{}, err
	}
	if err := tx.QueryRow(`SELECT COUNT(*) FROM attempts WHERE provider_id = ?`, id).Scan(&attempts); err != nil {
		return DeleteResult{}, err
	}
	now := formatTime(time.Now())
	result := DeleteResult{Archived: allCandidates > 0 || attempts > 0}
	if _, err := tx.Exec(`DELETE FROM antigravity_credentials WHERE upstream_key_id IN (SELECT id FROM upstream_keys WHERE provider_id = ?)`, id); err != nil {
		return DeleteResult{}, err
	}
	if result.Archived {
		if _, err := tx.Exec(`UPDATE providers SET enabled = 0, archived_at = ?, updated_at = ? WHERE id = ?`, now, now, id); err != nil {
			return DeleteResult{}, err
		}
		if _, err := tx.Exec(`UPDATE upstream_keys SET enabled = 0, auth_json = '', credential_revision = credential_revision + 1, archived_at = ?, updated_at = ? WHERE provider_id = ? AND archived_at IS NULL`, now, now, id); err != nil {
			return DeleteResult{}, err
		}
	} else {
		if _, err := tx.Exec(`DELETE FROM provider_endpoints WHERE provider_id = ?`, id); err != nil {
			return DeleteResult{}, err
		}
		if _, err := tx.Exec(`DELETE FROM upstream_keys WHERE provider_id = ?`, id); err != nil {
			return DeleteResult{}, err
		}
		if _, err := tx.Exec(`DELETE FROM providers WHERE id = ?`, id); err != nil {
			return DeleteResult{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return DeleteResult{}, err
	}
	s.invalidateConfig()
	return result, nil
}

func providerKeyIDs(tx *sql.Tx, providerID int64) (map[int64]struct{}, error) {
	rows, err := tx.Query(`SELECT id FROM upstream_keys WHERE provider_id = ? AND archived_at IS NULL`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[int64]struct{})
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		result[id] = struct{}{}
	}
	return result, rows.Err()
}

func (s *Store) providerEndpoints(providerID int64) (map[string]string, error) {
	rows, err := s.db.Query(`SELECT protocol, url FROM provider_endpoints WHERE provider_id = ?`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]string)
	for rows.Next() {
		var protocol, url string
		if err := rows.Scan(&protocol, &url); err != nil {
			return nil, err
		}
		result[protocol] = url
	}
	return result, rows.Err()
}

func (s *Store) providerKeys(providerID int64, includeSecret bool) ([]UpstreamKey, error) {
	rows, err := s.db.Query(`SELECT id, COALESCE(name, ''), secret, position, enabled, expires_at, runtime_status, COALESCE(runtime_reason, ''), recover_at, last_used_at, auth_json, file_name, access_token_expires_at, credential_revision, (SELECT identity_json FROM antigravity_credentials c WHERE c.upstream_key_id = upstream_keys.id) FROM upstream_keys WHERE provider_id = ? AND archived_at IS NULL ORDER BY position`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []UpstreamKey
	for rows.Next() {
		key, err := scanUpstreamKey(rows, nil, includeSecret)
		if err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

func scanUpstreamKey(row rowScanner, providerID *int64, includeSecret bool) (UpstreamKey, error) {
	var key UpstreamKey
	var expiresAt, recoverAt, lastUsedAt, accessExpiresAt sql.NullString
	var authJSON string
	var antigravityJSON sql.NullString
	destinations := []any{&key.ID, &key.Name, &key.Secret, &key.Position, &key.Enabled, &expiresAt, &key.RuntimeStatus, &key.RuntimeReason, &recoverAt, &lastUsedAt, &authJSON, &key.FileName, &accessExpiresAt, &key.CredentialRevision, &antigravityJSON}
	if providerID != nil {
		destinations = append([]any{providerID}, destinations...)
	}
	if err := row.Scan(destinations...); err != nil {
		return UpstreamKey{}, err
	}
	if authJSON != "" {
		auth, err := codex.ParseAuth([]byte(authJSON))
		if err != nil {
			return UpstreamKey{}, err
		}
		key.OAuthIdentity = &auth.Identity
		key.LastRefresh = auth.LastRefresh
	}
	if antigravityJSON.Valid {
		var metadata struct {
			antigravity.Identity
			LastRefresh *time.Time `json:"last_refresh"`
		}
		if err := json.Unmarshal([]byte(antigravityJSON.String), &metadata); err != nil {
			return UpstreamKey{}, err
		}
		key.AntigravityIdentity = &metadata.Identity
		key.LastRefresh = metadata.LastRefresh
	}
	var err error
	key.AccessTokenExpiresAt, err = parseNullableTime(accessExpiresAt)
	if err != nil {
		return UpstreamKey{}, err
	}
	key.SecretHint = secretHint(key.Secret)
	if !includeSecret {
		key.Secret = ""
	}
	if key.ExpiresAt, err = parseNullableTime(expiresAt); err != nil {
		return UpstreamKey{}, err
	}
	if key.RecoverAt, err = parseNullableTime(recoverAt); err != nil {
		return UpstreamKey{}, err
	}
	if key.LastUsedAt, err = parseNullableTime(lastUsedAt); err != nil {
		return UpstreamKey{}, err
	}
	return key, nil
}

type VirtualModel struct {
	ID         int64            `json:"id"`
	Name       string           `json:"name"`
	Enabled    bool             `json:"enabled"`
	Candidates []ModelCandidate `json:"candidates"`
	CreatedAt  time.Time        `json:"created_at"`
}

type VirtualModelPage struct {
	Items    []VirtualModel `json:"items"`
	Total    int            `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
}

type ModelCandidate struct {
	ID                     int64               `json:"id"`
	ProviderID             int64               `json:"provider_id"`
	ProviderName           string              `json:"provider_name"`
	UpstreamModel          string              `json:"upstream_model"`
	Position               int                 `json:"position"`
	Enabled                bool                `json:"enabled"`
	DefaultMaxOutputTokens int                 `json:"default_max_output_tokens"`
	MaxOutputTokens        int                 `json:"max_output_tokens"`
	RuntimeStatus          string              `json:"runtime_status"`
	Protocols              []CandidateProtocol `json:"protocols"`
	ConfigRevision         int64               `json:"-"`
}

type CandidateProtocol struct {
	Protocol              string   `json:"protocol"`
	Position              int      `json:"position"`
	SupportsStream        bool     `json:"supports_stream"`
	SupportsTools         bool     `json:"supports_tools"`
	SupportsParallelTools bool     `json:"supports_parallel_tools"`
	EffortLevels          []string `json:"effort_levels"`
	SupportsStreamUsage   bool     `json:"supports_stream_usage"`
}

type CreateVirtualModelInput struct {
	Name       string
	Candidates []CreateCandidateInput
}

type CreateCandidateInput struct {
	ID                     int64               `json:"id"`
	ProviderID             int64               `json:"provider_id"`
	UpstreamModel          string              `json:"upstream_model"`
	DefaultMaxOutputTokens int                 `json:"default_max_output_tokens"`
	MaxOutputTokens        int                 `json:"max_output_tokens"`
	Protocols              []CandidateProtocol `json:"protocols"`
}

func (s *Store) GetVirtualModel(id int64) (VirtualModel, error) {
	model, err := scanVirtualModel(s.db.QueryRow(`SELECT id, name, enabled, created_at FROM virtual_models WHERE id = ? AND archived_at IS NULL`, id))
	if err != nil {
		return VirtualModel{}, err
	}
	models := []VirtualModel{model}
	if err := s.hydrateVirtualModels(models); err != nil {
		return VirtualModel{}, err
	}
	return models[0], nil
}

func (s *Store) ListVirtualModels() ([]VirtualModel, error) {
	rows, err := s.db.Query(`SELECT id, name, enabled, created_at FROM virtual_models WHERE archived_at IS NULL ORDER BY name`)
	if err != nil {
		return nil, err
	}
	models := make([]VirtualModel, 0)
	for rows.Next() {
		model, err := scanVirtualModel(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		models = append(models, model)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if err := s.hydrateVirtualModels(models); err != nil {
		return nil, err
	}
	return models, nil
}

func (s *Store) ListVirtualModelsPage(page, pageSize int, name string, enabled *bool) (VirtualModelPage, error) {
	where := "archived_at IS NULL"
	args := []any{}
	if name != "" {
		where += " AND instr(name, ?) > 0"
		args = append(args, name)
	}
	if enabled != nil {
		where += " AND enabled = ?"
		args = append(args, *enabled)
	}

	var total int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM virtual_models WHERE "+where, args...).Scan(&total); err != nil {
		return VirtualModelPage{}, err
	}
	listArgs := append([]any(nil), args...)
	listArgs = append(listArgs, pageSize, (page-1)*pageSize)
	rows, err := s.db.Query(`SELECT id, name, enabled, created_at FROM virtual_models WHERE `+where+` ORDER BY name LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return VirtualModelPage{}, err
	}
	models := make([]VirtualModel, 0)
	for rows.Next() {
		model, err := scanVirtualModel(rows)
		if err != nil {
			rows.Close()
			return VirtualModelPage{}, err
		}
		models = append(models, model)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return VirtualModelPage{}, err
	}
	rows.Close()
	if err := s.hydrateVirtualModels(models); err != nil {
		return VirtualModelPage{}, err
	}
	return VirtualModelPage{Items: models, Total: total, Page: page, PageSize: pageSize}, nil
}

func scanVirtualModel(row rowScanner) (VirtualModel, error) {
	var model VirtualModel
	var createdAt string
	if err := row.Scan(&model.ID, &model.Name, &model.Enabled, &createdAt); err != nil {
		return VirtualModel{}, err
	}
	var err error
	model.CreatedAt, err = time.Parse(timestampLayout, createdAt)
	if err != nil {
		return VirtualModel{}, err
	}
	model.Candidates = []ModelCandidate{}
	return model, nil
}

func (s *Store) hydrateVirtualModels(models []VirtualModel) error {
	if len(models) == 0 {
		return nil
	}
	modelIDs := make([]int64, len(models))
	modelsByID := make(map[int64]int, len(models))
	for index := range models {
		modelIDs[index] = models[index].ID
		modelsByID[models[index].ID] = index
	}
	placeholders, args := idQuery(modelIDs)
	rows, err := s.db.Query(`SELECT c.virtual_model_id, c.id, c.provider_id, p.name, c.upstream_model, c.position, c.enabled, c.default_max_output_tokens, c.max_output_tokens, c.runtime_status, c.config_revision FROM model_candidates c JOIN providers p ON p.id = c.provider_id WHERE c.virtual_model_id IN (`+placeholders+`) AND c.archived_at IS NULL ORDER BY c.virtual_model_id, c.position`, args...)
	if err != nil {
		return err
	}
	type candidateLocation struct{ model, candidate int }
	locations := make(map[int64]candidateLocation)
	candidateIDs := make([]int64, 0)
	for rows.Next() {
		var modelID int64
		var candidate ModelCandidate
		if err := rows.Scan(&modelID, &candidate.ID, &candidate.ProviderID, &candidate.ProviderName, &candidate.UpstreamModel, &candidate.Position, &candidate.Enabled, &candidate.DefaultMaxOutputTokens, &candidate.MaxOutputTokens, &candidate.RuntimeStatus, &candidate.ConfigRevision); err != nil {
			rows.Close()
			return err
		}
		candidate.Protocols = []CandidateProtocol{}
		modelIndex := modelsByID[modelID]
		models[modelIndex].Candidates = append(models[modelIndex].Candidates, candidate)
		locations[candidate.ID] = candidateLocation{model: modelIndex, candidate: len(models[modelIndex].Candidates) - 1}
		candidateIDs = append(candidateIDs, candidate.ID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if len(candidateIDs) == 0 {
		return nil
	}
	placeholders, args = idQuery(candidateIDs)
	protocolRows, err := s.db.Query(`SELECT candidate_id, protocol, position, supports_stream, supports_tools, supports_parallel_tools, effort_levels_json, supports_stream_usage FROM candidate_protocols WHERE candidate_id IN (`+placeholders+`) ORDER BY candidate_id, position`, args...)
	if err != nil {
		return err
	}
	defer protocolRows.Close()
	for protocolRows.Next() {
		var candidateID int64
		var protocol CandidateProtocol
		var effortLevelsJSON string
		if err := protocolRows.Scan(&candidateID, &protocol.Protocol, &protocol.Position, &protocol.SupportsStream, &protocol.SupportsTools, &protocol.SupportsParallelTools, &effortLevelsJSON, &protocol.SupportsStreamUsage); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(effortLevelsJSON), &protocol.EffortLevels); err != nil {
			return err
		}
		location := locations[candidateID]
		candidate := &models[location.model].Candidates[location.candidate]
		candidate.Protocols = append(candidate.Protocols, protocol)
	}
	return protocolRows.Err()
}

func (s *Store) VirtualModelName(id int64) (string, error) {
	var name string
	err := s.db.QueryRow(`SELECT name FROM virtual_models WHERE id = ? AND archived_at IS NULL`, id).Scan(&name)
	return name, err
}

func (s *Store) CreateVirtualModel(input CreateVirtualModelInput) (VirtualModel, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return VirtualModel{}, err
	}
	defer tx.Rollback()
	if err := validateCandidateProtocols(tx, input.Candidates); err != nil {
		return VirtualModel{}, err
	}
	now := time.Now().UTC()
	if _, err := tx.Exec(`UPDATE virtual_models SET name = name || '#archived-' || id, updated_at = ? WHERE name = ? AND archived_at IS NOT NULL`, formatTime(now), input.Name); err != nil {
		return VirtualModel{}, err
	}
	result, err := tx.Exec(`INSERT INTO virtual_models (name, enabled, created_at, updated_at) VALUES (?, 1, ?, ?)`, input.Name, formatTime(now), formatTime(now))
	if err != nil {
		return VirtualModel{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return VirtualModel{}, err
	}
	for position, candidate := range input.Candidates {
		candidateResult, err := tx.Exec(`INSERT INTO model_candidates (virtual_model_id, provider_id, upstream_model, position, enabled, default_max_output_tokens, max_output_tokens, created_at, updated_at) VALUES (?, ?, ?, ?, 1, ?, ?, ?, ?)`, id, candidate.ProviderID, candidate.UpstreamModel, position, candidate.DefaultMaxOutputTokens, candidate.MaxOutputTokens, formatTime(now), formatTime(now))
		if err != nil {
			return VirtualModel{}, err
		}
		candidateID, err := candidateResult.LastInsertId()
		if err != nil {
			return VirtualModel{}, err
		}
		for protocolPosition, protocol := range candidate.Protocols {
			effortLevels, err := json.Marshal(protocol.EffortLevels)
			if err != nil {
				return VirtualModel{}, err
			}
			if _, err := tx.Exec(`INSERT INTO candidate_protocols (candidate_id, protocol, position, supports_stream, supports_tools, supports_parallel_tools, effort_levels_json, supports_stream_usage) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, candidateID, protocol.Protocol, protocolPosition, protocol.SupportsStream, protocol.SupportsTools, protocol.SupportsParallelTools, string(effortLevels), protocol.SupportsStreamUsage); err != nil {
				return VirtualModel{}, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return VirtualModel{}, err
	}
	s.invalidateConfig()
	return VirtualModel{ID: id, Name: input.Name, Enabled: true, CreatedAt: now}, nil
}

func (s *Store) SetVirtualModelEnabled(id int64, enabled bool) error {
	if err := updateEnabled(s.db, "virtual_models", id, enabled); err != nil {
		return err
	}
	s.invalidateConfig()
	return nil
}

func (s *Store) UpdateVirtualModel(id int64, input CreateVirtualModelInput) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := validateCandidateProtocols(tx, input.Candidates); err != nil {
		return err
	}
	now := formatTime(time.Now())
	if _, err := tx.Exec(`UPDATE virtual_models SET name = name || '#archived-' || id, updated_at = ? WHERE name = ? AND archived_at IS NOT NULL`, now, input.Name); err != nil {
		return err
	}
	result, err := tx.Exec(`UPDATE virtual_models SET name = ?, updated_at = ? WHERE id = ? AND archived_at IS NULL`, input.Name, now, id)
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
	existing, err := candidateIDs(tx, id)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE model_candidates SET position = -id WHERE virtual_model_id = ?`, id); err != nil {
		return err
	}
	for position, candidate := range input.Candidates {
		candidateID := candidate.ID
		if candidateID == 0 {
			candidateResult, err := tx.Exec(`INSERT INTO model_candidates (virtual_model_id, provider_id, upstream_model, position, enabled, default_max_output_tokens, max_output_tokens, created_at, updated_at) VALUES (?, ?, ?, ?, 1, ?, ?, ?, ?)`, id, candidate.ProviderID, candidate.UpstreamModel, position, candidate.DefaultMaxOutputTokens, candidate.MaxOutputTokens, now, now)
			if err != nil {
				return err
			}
			candidateID, err = candidateResult.LastInsertId()
			if err != nil {
				return err
			}
		} else {
			if _, ok := existing[candidateID]; !ok {
				return sql.ErrNoRows
			}
			if _, err := tx.Exec(`UPDATE model_candidates SET provider_id = ?, upstream_model = ?, position = ?, default_max_output_tokens = ?, max_output_tokens = ?, config_revision = config_revision + 1, runtime_status = 'available', runtime_reason = NULL, updated_at = ? WHERE id = ?`, candidate.ProviderID, candidate.UpstreamModel, position, candidate.DefaultMaxOutputTokens, candidate.MaxOutputTokens, now, candidateID); err != nil {
				return err
			}
			delete(existing, candidateID)
		}
		if _, err := tx.Exec(`DELETE FROM candidate_protocols WHERE candidate_id = ?`, candidateID); err != nil {
			return err
		}
		if err := insertCandidateProtocols(tx, candidateID, candidate.Protocols); err != nil {
			return err
		}
	}
	for candidateID := range existing {
		var references int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM attempts WHERE candidate_id = ?`, candidateID).Scan(&references); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM candidate_protocols WHERE candidate_id = ?`, candidateID); err != nil {
			return err
		}
		if references > 0 {
			_, err = tx.Exec(`UPDATE model_candidates SET enabled = 0, archived_at = ?, updated_at = ? WHERE id = ?`, now, now, candidateID)
		} else {
			_, err = tx.Exec(`DELETE FROM model_candidates WHERE id = ?`, candidateID)
		}
		if err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.invalidateConfig()
	return nil
}

func validateCandidateProtocols(tx *sql.Tx, candidates []CreateCandidateInput) error {
	for index := range candidates {
		candidate := &candidates[index]
		var kind string
		if err := tx.QueryRow(`SELECT kind FROM providers WHERE id = ? AND archived_at IS NULL`, candidate.ProviderID).Scan(&kind); err != nil {
			return err
		}
		if kind == ProviderCodexOAuth {
			candidate.DefaultMaxOutputTokens = 0
			candidate.MaxOutputTokens = 0
		}
		if kind == ProviderAntigravityOAuth {
			if candidate.DefaultMaxOutputTokens <= 0 || candidate.MaxOutputTokens < candidate.DefaultMaxOutputTokens {
				return apperr.New("antigravity_limit", "Antigravity 最大输出 Token 配置无效")
			}
			for _, entry := range candidate.Protocols {
				if len(entry.EffortLevels) > 0 {
					return apperr.New("antigravity_effort", "Antigravity 尚不支持显式推理强度")
				}
			}
		}
		for _, protocol := range candidate.Protocols {
			var exists int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM provider_endpoints WHERE provider_id = ? AND protocol = ?`, candidate.ProviderID, protocol.Protocol).Scan(&exists); err != nil {
				return err
			}
			if exists == 0 {
				return apperr.Wrap("endpoint_required", fmt.Errorf("供应商未配置协议端点：%s", protocol.Protocol), map[string]string{"protocol": protocol.Protocol})
			}
		}
	}
	return nil
}

func (s *Store) DeleteVirtualModel(id int64) (DeleteResult, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return DeleteResult{}, err
	}
	defer tx.Rollback()
	var name string
	if err := tx.QueryRow(`SELECT name FROM virtual_models WHERE id = ? AND archived_at IS NULL`, id).Scan(&name); err != nil {
		return DeleteResult{}, err
	}
	var requests, attempts int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM requests WHERE virtual_model = ?`, name).Scan(&requests); err != nil {
		return DeleteResult{}, err
	}
	if err := tx.QueryRow(`SELECT COUNT(*) FROM attempts WHERE candidate_id IN (SELECT id FROM model_candidates WHERE virtual_model_id = ?)`, id).Scan(&attempts); err != nil {
		return DeleteResult{}, err
	}
	result := DeleteResult{Archived: requests > 0 || attempts > 0}
	if result.Archived {
		now := formatTime(time.Now())
		if _, err := tx.Exec(`UPDATE virtual_models SET enabled = 0, archived_at = ?, updated_at = ? WHERE id = ?`, now, now, id); err != nil {
			return DeleteResult{}, err
		}
		if _, err := tx.Exec(`UPDATE model_candidates SET enabled = 0, archived_at = ?, updated_at = ? WHERE virtual_model_id = ? AND archived_at IS NULL`, now, now, id); err != nil {
			return DeleteResult{}, err
		}
	} else {
		if _, err := tx.Exec(`DELETE FROM candidate_protocols WHERE candidate_id IN (SELECT id FROM model_candidates WHERE virtual_model_id = ?)`, id); err != nil {
			return DeleteResult{}, err
		}
		if _, err := tx.Exec(`DELETE FROM model_candidates WHERE virtual_model_id = ?`, id); err != nil {
			return DeleteResult{}, err
		}
		if _, err := tx.Exec(`DELETE FROM virtual_models WHERE id = ?`, id); err != nil {
			return DeleteResult{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return DeleteResult{}, err
	}
	s.invalidateConfig()
	return result, nil
}

func candidateIDs(tx *sql.Tx, modelID int64) (map[int64]struct{}, error) {
	rows, err := tx.Query(`SELECT id FROM model_candidates WHERE virtual_model_id = ? AND archived_at IS NULL`, modelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[int64]struct{})
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		result[id] = struct{}{}
	}
	return result, rows.Err()
}

func insertCandidateProtocols(tx *sql.Tx, candidateID int64, protocols []CandidateProtocol) error {
	for position, protocol := range protocols {
		effortLevels, err := json.Marshal(protocol.EffortLevels)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO candidate_protocols (candidate_id, protocol, position, supports_stream, supports_tools, supports_parallel_tools, effort_levels_json, supports_stream_usage) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, candidateID, protocol.Protocol, position, protocol.SupportsStream, protocol.SupportsTools, protocol.SupportsParallelTools, string(effortLevels), protocol.SupportsStreamUsage); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) modelCandidates(modelID int64) ([]ModelCandidate, error) {
	models := []VirtualModel{{ID: modelID, Candidates: []ModelCandidate{}}}
	if err := s.hydrateVirtualModels(models); err != nil {
		return nil, err
	}
	return models[0].Candidates, nil
}

func updateEnabled(db *sql.DB, table string, id int64, enabled bool) error {
	query := fmt.Sprintf("UPDATE %s SET enabled = ?, updated_at = ? WHERE id = ? AND archived_at IS NULL", table)
	result, err := db.Exec(query, enabled, formatTime(time.Now()), id)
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
	return nil
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func parseNullableTime(value sql.NullString) (*time.Time, error) {
	if !value.Valid {
		return nil, nil
	}
	parsed, err := time.Parse(timestampLayout, value.String)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func nullableTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return formatTime(*value)
}

func optionalBool(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}

func normalizeProvider(input *CreateProviderInput) error {
	if input.Kind == "" {
		input.Kind = ProviderGeneric
	}
	switch input.Kind {
	case ProviderGeneric:
	case ProviderAntigravityOAuth:
		if len(input.Keys) > 0 || len(input.StaticHeaders) > 0 || input.AuthHeader != "" || input.AuthType != "" && input.AuthType != "oauth" || len(input.QuotaCodes) > 0 {
			return apperr.New("antigravity_auth", "Antigravity OAuth 不接受静态鉴权、密钥或额度错误码编辑")
		}
		if len(input.Endpoints) > 0 && (len(input.Endpoints) != 1 || input.Endpoints[protocol.Antigravity] != antigravity.StreamEndpoint) {
			return apperr.New("antigravity_endpoint", "Antigravity OAuth 端点固定")
		}
		input.AuthType = "oauth"
		input.StaticHeaders = map[string]string{}
		input.QuotaCodes = []string{}
		input.Endpoints = map[string]string{protocol.Antigravity: antigravity.StreamEndpoint}
	case ProviderCodexOAuth:
		if len(input.Keys) > 0 || len(input.StaticHeaders) > 0 || input.AuthHeader != "" || input.AuthType != "" && input.AuthType != "oauth" {
			return apperr.New("codex_auth", "Codex OAuth 不接受静态鉴权或密钥编辑")
		}
		if len(input.Endpoints) > 0 && (len(input.Endpoints) != 1 || input.Endpoints[protocol.Responses] != codex.ResponsesEndpoint) {
			return apperr.New("codex_endpoint", "Codex OAuth 端点固定")
		}
		input.AuthType = "oauth"
		input.StaticHeaders = map[string]string{}
		if input.QuotaCodes == nil {
			input.QuotaCodes = []string{}
		}
		input.Endpoints = map[string]string{protocol.Responses: codex.ResponsesEndpoint}
	default:
		return apperr.New("invalid_provider_type", "供应商类型无效")
	}
	return nil
}
