package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/Sanjeever/model-confluence/internal/protocol"
)

type SessionSummary struct {
	// Ref 是客户端会话在本网关中的关联标识。
	Ref string `json:"session_ref"`
	// Source 是提供会话标识的请求头名称。
	Source string `json:"session_source"`
	// AccessKeyName 是最近一次请求使用的访问密钥名称。
	AccessKeyName string `json:"access_key_name"`
	// VirtualModel 是最近一次请求选择的虚拟模型。
	VirtualModel string `json:"virtual_model"`
	// LastRequestAt 是统计范围内最后一次请求的开始时间。
	LastRequestAt string `json:"last_request_at"`
	// Requests 包括未结束和失败的请求。
	Requests int `json:"requests"`
	// Reported 表示有缓存读取数据的请求数。
	Reported int `json:"reported"`
	// CacheRead 是已报告的缓存读取总量。
	CacheRead *int64 `json:"cache_read_tokens"`
	// CacheWrite 是已报告的缓存写入总量。
	CacheWrite *int64 `json:"cache_write_tokens"`
	// Output 是已报告的输出总量。
	Output *int64 `json:"output_tokens"`
}

type SessionPage struct {
	// Items 按最近活动时间倒序返回本页会话。
	Items []SessionSummary `json:"items"`
	// Total 是符合筛选条件的会话数。
	Total int `json:"total"`
}

// SQLite 只有一个 max 聚合时，未分组的名称快照来自该时间对应的请求。
const sessionTotals = `SELECT session_ref, session_source, coalesce(access_key_name,''), coalesce(virtual_model,''),
	max(created_at), count(*), count(cache_read_tokens), sum(cache_read_tokens), sum(cache_write_tokens), sum(output_tokens)
	FROM requests WHERE `

func (item *SessionSummary) scan(row rowScanner) error {
	return row.Scan(&item.Ref, &item.Source, &item.AccessKeyName, &item.VirtualModel, &item.LastRequestAt,
		&item.Requests, &item.Reported, &item.CacheRead, &item.CacheWrite, &item.Output)
}

func (s *Store) ListSessions(ctx context.Context, from, to time.Time, keyID *int64, page, size int) (SessionPage, error) {
	result := SessionPage{Items: []SessionSummary{}}
	where := "session_ref IS NOT NULL AND created_at >= ? AND created_at < ?"
	args := []any{formatTime(from), formatTime(to)}
	if keyID != nil {
		where += " AND access_key_id = ?"
		args = append(args, *keyID)
	}
	if err := s.db.QueryRowContext(ctx, "SELECT count(DISTINCT session_ref) FROM requests WHERE "+where, args...).Scan(&result.Total); err != nil {
		return result, err
	}
	rows, err := s.db.QueryContext(ctx, sessionTotals+where+` GROUP BY session_ref
		ORDER BY max(created_at) DESC, session_ref LIMIT ? OFFSET ?`, append(args, size, (page-1)*size)...)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var item SessionSummary
		if err := item.scan(rows); err != nil {
			return result, err
		}
		result.Items = append(result.Items, item)
	}
	return result, rows.Err()
}

type SessionCall struct {
	// ID 用于打开完整请求详情。
	ID string `json:"id"`
	// CreatedAt 是入站时间。
	CreatedAt string `json:"created_at"`
	// Status 是请求结果。
	Status string `json:"status"`
	// VirtualModel 是客户端请求的模型。
	VirtualModel string `json:"virtual_model"`
	// Provider 是最后一次尝试的供应商快照。
	Provider string `json:"provider"`
	// Key 是最后一次尝试的密钥名称。
	Key string `json:"key_name"`
	// Model 是最后一次尝试的真实模型。
	Model string `json:"model"`
	// Protocol 是最后一次尝试的上游协议。
	Protocol string `json:"protocol"`
	// Attempts 是本次请求已创建的尝试数。
	Attempts int `json:"attempts"`
	// Context 表示包含缓存的输入总量，分量不全时未知。
	Context *int64 `json:"context_tokens"`
	// CacheRead 是本次缓存读取量。
	CacheRead *int64 `json:"cache_read_tokens"`
	// CacheWrite 是本次缓存写入量。
	CacheWrite *int64 `json:"cache_write_tokens"`
	// Output 是模型输出量。
	Output *int64 `json:"output_tokens"`
	// FirstContentMS 是首内容延迟。
	FirstContentMS *int64 `json:"first_content_ms"`
	// PreviousRead 用于比较相邻成功请求的缓存读取。
	PreviousRead *int64 `json:"previous_read"`
	// PreviousID 可回查比较基准。
	PreviousID string `json:"previous_id,omitempty"`
	// Changes 是相邻请求间观察到的变化，并不表示因果。
	Changes []string `json:"changes"`
	// providerID 使供应商改名不被记为切换。
	providerID int64
	// keyID 区分同名上游账号。
	keyID int64
}

type SessionTimeline struct {
	// Summary 统计该会话全部保留的请求。
	Summary SessionSummary `json:"summary"`
	// Items 按请求开始时间正序排列。
	Items []SessionCall `json:"items"`
}

func (s *Store) SessionTimeline(ctx context.Context, ref string, page, size int) (SessionTimeline, error) {
	result := SessionTimeline{Items: []SessionCall{}}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	if err := result.Summary.scan(tx.QueryRowContext(ctx, sessionTotals+"session_ref = ? GROUP BY session_ref", ref)); err != nil {
		return result, err
	}
	// 多取上一页末行，保持跨页比较一致。每个请求仅取最后一次尝试，避免重复累计。
	offset := (page - 1) * size
	extra := min(1, offset)
	rows, err := tx.QueryContext(ctx, `SELECT r.id, r.created_at, r.status, coalesce(r.virtual_model,''),
		coalesce(a.provider_id,0), coalesce(a.provider_name,''), coalesce(a.upstream_key_id,0), coalesce(a.upstream_key_name,''),
		coalesce(a.upstream_model,''), coalesce(a.upstream_protocol,''),
		(SELECT count(*) FROM attempts WHERE request_id=r.id),
		r.input_tokens, r.cache_read_tokens, r.cache_write_tokens, r.output_tokens, r.first_content_ms
		FROM requests r LEFT JOIN attempts a ON a.id=(
			SELECT id FROM attempts WHERE request_id=r.id ORDER BY position DESC LIMIT 1)
		WHERE r.session_ref=? ORDER BY r.created_at, r.id LIMIT ? OFFSET ?`, ref, size+extra, offset-extra)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	var previous SessionCall
	for rows.Next() {
		item := SessionCall{Changes: []string{}}
		if err := rows.Scan(&item.ID, &item.CreatedAt, &item.Status, &item.VirtualModel,
			&item.providerID, &item.Provider, &item.keyID, &item.Key, &item.Model, &item.Protocol, &item.Attempts,
			&item.Context, &item.CacheRead, &item.CacheWrite, &item.Output, &item.FirstContentMS); err != nil {
			return result, err
		}
		item.normalizeContext()
		if previous.Status == "completed" && item.Status == "completed" {
			item.compare(previous)
		}
		if extra == 0 {
			result.Items = append(result.Items, item)
		}
		extra = 0
		previous = item
	}
	return result, rows.Err()
}

func (call *SessionCall) normalizeContext() {
	if call.Context == nil {
		return
	}
	switch call.Protocol {
	case protocol.Chat, protocol.Responses:
		// prompt_tokens 和 input_tokens 已经包含缓存读取。
	case protocol.Messages:
		if call.CacheRead == nil || call.CacheWrite == nil {
			call.Context = nil
			return
		}
		*call.Context += *call.CacheRead + *call.CacheWrite
	case protocol.Antigravity:
		// AntigravityAccountingUsage 仅在上游报告缓存时扣除读取量。
		if call.CacheRead != nil {
			*call.Context += *call.CacheRead
		}
	default:
		call.Context = nil
	}
}

func (call *SessionCall) compare(previous SessionCall) {
	call.PreviousID = previous.ID
	call.PreviousRead = previous.CacheRead
	if call.providerID != previous.providerID {
		call.Changes = append(call.Changes, "provider")
	} else if call.keyID != previous.keyID {
		call.Changes = append(call.Changes, "key")
	}
	if call.Model != previous.Model {
		call.Changes = append(call.Changes, "model")
	}
	if call.Protocol != previous.Protocol {
		call.Changes = append(call.Changes, "protocol")
	}
	if call.Context != nil && previous.Context != nil && *call.Context < *previous.Context {
		call.Changes = append(call.Changes, "shorter_context")
	}
}
