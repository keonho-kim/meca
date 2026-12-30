// Purpose: Find HTTP endpoint suggestions without installing code or sending workspace information.
// Pattern: Read-only public registry adapter.
// Usage: The user explicitly submits a registry query through the MCP settings.
// Related: internal/mcp/runtime.go.
package mcp

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"
)

func registry(ctx context.Context, params json.RawMessage) ([]Server, error) {
	var input struct{ Search string }
	if json.Unmarshal(params, &input) != nil || len(input.Search) > 120 || strings.TrimSpace(input.Search) == "" {
		return nil, invalid("registry search")
	}
	ctx, stop := context.WithTimeout(ctx, 12*time.Second)
	defer stop()
	address := "https://registry.modelcontextprotocol.io/v0.1/servers?limit=40&version=latest&search=" + url.QueryEscape(input.Search)
	return searchRegistry(ctx, address)
}

func searchRegistry(ctx context.Context, address string) ([]Server, error) {
	data, err := publicMetadata(ctx, address, "application/json", "registry", 2<<20)
	if err != nil {
		return nil, err
	}
	var catalog struct {
		Servers []struct {
			Server struct {
				Name    string
				Remotes []struct{ Type, URL string }
			}
		}
	}
	if json.Unmarshal(data, &catalog) != nil {
		return nil, failed(ctx, "registry")
	}
	out := []Server{}
	for _, item := range catalog.Servers {
		for _, remote := range item.Server.Remotes {
			if remote.Type != "streamable-http" || !strings.HasPrefix(remote.URL, "https://") {
				continue
			}
			pieces := strings.Split(item.Server.Name, "/")
			s := Server{Scope: "project", Name: pieces[len(pieces)-1], Transport: "http", Target: remote.URL}
			if validate(s) == nil {
				out = append(out, s)
			}
		}
	}
	return out, nil
}
