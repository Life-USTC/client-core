// Package mcp connects Life@USTC clients to the Server's MCP endpoint.
package mcp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	mcpclient "github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/client/transport"
	mcpgo "github.com/mark3labs/mcp-go/mcp"
)

// Client opens independent authenticated MCP sessions.
type Client struct {
	endpoint   string
	httpClient *http.Client
	info       mcpgo.Implementation
}

// Session is an initialized connection using one user's token.
type Session struct {
	client *mcpclient.Client
}

func IsAuthorizationRequired(err error) bool {
	return errors.Is(err, transport.ErrAuthorizationRequired) ||
		errors.Is(err, transport.ErrOAuthAuthorizationRequired)
}

func New(endpoint string, httpClient *http.Client, info mcpgo.Implementation) *Client {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Client{endpoint: endpoint, httpClient: httpClient, info: info}
}

func (c *Client) OpenSession(ctx context.Context, token string) (*Session, error) {
	headers := make(map[string]string)
	if token = strings.TrimSpace(token); token != "" {
		headers["Authorization"] = "Bearer " + token
	}
	session, err := mcpclient.NewStreamableHttpClient(
		c.endpoint,
		transport.WithHTTPBasicClient(c.httpClient),
		transport.WithHTTPHeaders(headers),
	)
	if err != nil {
		return nil, fmt.Errorf("create mcp client: %w", err)
	}
	if err := session.Start(ctx); err != nil {
		_ = session.Close()
		return nil, fmt.Errorf("start mcp client: %w", err)
	}
	req := mcpgo.InitializeRequest{}
	req.Params.ProtocolVersion = mcpgo.LATEST_PROTOCOL_VERSION
	req.Params.ClientInfo = c.info
	if _, err := session.Initialize(ctx, req); err != nil {
		_ = session.Close()
		return nil, fmt.Errorf("initialize mcp client: %w", err)
	}
	return &Session{client: session}, nil
}

func (s *Session) Close() error {
	if s == nil || s.client == nil {
		return nil
	}
	return s.client.Close()
}

func (s *Session) Tools(ctx context.Context) ([]mcpgo.Tool, error) {
	result, err := s.client.ListTools(ctx, mcpgo.ListToolsRequest{})
	if err != nil {
		return nil, fmt.Errorf("list mcp tools: %w", err)
	}
	return result.Tools, nil
}

func (s *Session) Call(ctx context.Context, name string, arguments map[string]any) (*mcpgo.CallToolResult, error) {
	req := mcpgo.CallToolRequest{}
	req.Params.Name = name
	req.Params.Arguments = arguments
	result, err := s.client.CallTool(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("call mcp tool %s: %w", name, err)
	}
	return result, nil
}

type ResourceCatalog struct {
	Resources []mcpgo.Resource         `json:"resources"`
	Templates []mcpgo.ResourceTemplate `json:"resourceTemplates"`
}

// Resources returns the complete resource and template catalogs.
func (s *Session) Resources(ctx context.Context) (ResourceCatalog, error) {
	resources, err := s.client.ListResources(ctx, mcpgo.ListResourcesRequest{})
	if err != nil {
		return ResourceCatalog{}, fmt.Errorf("list mcp resources: %w", err)
	}
	templates, err := s.client.ListResourceTemplates(ctx, mcpgo.ListResourceTemplatesRequest{})
	if err != nil {
		return ResourceCatalog{}, fmt.Errorf("list mcp resource templates: %w", err)
	}
	return ResourceCatalog{Resources: resources.Resources, Templates: templates.ResourceTemplates}, nil
}

func (s *Session) ReadResource(ctx context.Context, uri string) (*mcpgo.ReadResourceResult, error) {
	request := mcpgo.ReadResourceRequest{}
	request.Params.URI = uri
	result, err := s.client.ReadResource(ctx, request)
	if err != nil {
		return nil, fmt.Errorf("read mcp resource: %w", err)
	}
	return result, nil
}

func (s *Session) Prompts(ctx context.Context) (*mcpgo.ListPromptsResult, error) {
	result, err := s.client.ListPrompts(ctx, mcpgo.ListPromptsRequest{})
	if err != nil {
		return nil, fmt.Errorf("list mcp prompts: %w", err)
	}
	return result, nil
}

func (s *Session) GetPrompt(ctx context.Context, name string, arguments map[string]string) (*mcpgo.GetPromptResult, error) {
	request := mcpgo.GetPromptRequest{}
	request.Params.Name = name
	request.Params.Arguments = arguments
	result, err := s.client.GetPrompt(ctx, request)
	if err != nil {
		return nil, fmt.Errorf("get mcp prompt: %w", err)
	}
	return result, nil
}
