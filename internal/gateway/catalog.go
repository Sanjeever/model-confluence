package gateway

import (
	"context"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Sanjeever/model-confluence/internal/apperr"
	"github.com/Sanjeever/model-confluence/internal/protocol"
	"github.com/Sanjeever/model-confluence/internal/store"
)

type ModelCatalog struct {
	// 所有成功目录的模型名并集。
	Models []string `json:"models"`
	// 按配置入口分组的查询结果。
	Directories []DirectoryResult `json:"directories,omitempty"`
}

type DirectoryResult struct {
	// 共用此目录的协议入口，不代表生成能力。
	Protocols []string `json:"protocols"`
	// 此目录实际返回的模型名。
	Models []string `json:"models"`
	// 该目录独立的读取错误。
	Failure *apperr.Response `json:"failure,omitempty"`
}

// ProbeCatalog 最多查询三个不同的端点，共享同一超时，按协议顺序汇总。
func (h *Handler) ProbeCatalog(ctx context.Context, provider store.Provider) (*ModelCatalog, error) {
	catalog := &ModelCatalog{Models: []string{}}
	var endpoints []string
	indices := make(map[string]int)
	for _, entry := range []struct{ name, suffix string }{
		{protocol.Chat, "/chat/completions"}, {protocol.Responses, "/responses"}, {protocol.Messages, "/messages"},
	} {
		raw := provider.Endpoints[entry.name]
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil {
			return nil, ErrProviderNoEndpoint
		}
		u.Path = strings.TrimSuffix(strings.TrimRight(u.Path, "/"), entry.suffix) + "/models"
		endpoint := u.String()
		i, exists := indices[endpoint]
		if !exists {
			i = len(endpoints)
			indices[endpoint] = i
			endpoints = append(endpoints, endpoint)
			catalog.Directories = append(catalog.Directories, DirectoryResult{Models: []string{}})
		}
		d := &catalog.Directories[i]
		d.Protocols = append(d.Protocols, entry.name)
	}
	if len(endpoints) == 0 {
		return nil, ErrProviderNoEndpoint
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	var singleErr error
	for i, endpoint := range endpoints {
		wg.Go(func() {
			d := &catalog.Directories[i]
			names, err := h.readDirectory(ctx, endpoint, d.Protocols[0] == protocol.Messages, provider)
			if err != nil {
				if len(endpoints) == 1 {
					singleErr = err
				}
				failure := apperr.From(err)
				d.Failure = &failure
				return
			}
			d.Models = names
		})
	}
	wg.Wait()
	seen := make(map[string]bool)
	for _, d := range catalog.Directories {
		for _, name := range d.Models {
			if !seen[name] {
				seen[name] = true
				catalog.Models = append(catalog.Models, name)
			}
		}
	}
	sort.Strings(catalog.Models)
	if singleErr != nil {
		return nil, singleErr
	}
	return catalog, nil
}
