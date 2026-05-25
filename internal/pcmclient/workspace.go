package pcmclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

type Workspace struct {
	VirtualRootTenantID string `json:"virtualRootTenantId"`
	TenantID            string `json:"tenantId"`
	ServerID            string `json:"serverId"`
	ServerFQDN          string `json:"serverFqdn"`
	ServerPort          int32  `json:"serverPort"`
}

type WorkspaceClient interface {
	EnsureWorkspace(ctx context.Context, workspace Workspace) error
	DeleteWorkspace(ctx context.Context, virtualRootTenantID string) error
}

type WorkspaceHTTPClient struct {
	baseURL    string
	httpClient *http.Client
}

func NewWorkspaceHTTPClient(baseURL string) *WorkspaceHTTPClient {
	return &WorkspaceHTTPClient{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

type ErrorReason string

const (
	ErrorReasonUnavailable ErrorReason = "PCMUnavailable"
	ErrorReasonAuth        ErrorReason = "PCMAuthError"
	ErrorReasonBadRequest  ErrorReason = "PCMBadRequest"
	ErrorReasonUnknown     ErrorReason = "PCMError"
)

type WorkspaceError struct {
	Reason     ErrorReason
	StatusCode int
	Message    string
	Retryable  bool
}

func (e *WorkspaceError) Error() string {
	if e.StatusCode == 0 {
		return e.Message
	}
	return fmt.Sprintf("pcm returned %d: %s", e.StatusCode, e.Message)
}

func (c *WorkspaceHTTPClient) EnsureWorkspace(ctx context.Context, workspace Workspace) error {
	if c == nil || c.baseURL == "" {
		return &WorkspaceError{Reason: ErrorReasonUnavailable, Message: "PCM address is not configured", Retryable: true}
	}

	getResp, err := c.do(ctx, http.MethodGet, "/workspaces/"+workspace.VirtualRootTenantID, nil)
	if err != nil {
		return err
	}
	defer closeResponse(getResp)
	if getResp.StatusCode == http.StatusOK {
		var observed Workspace
		if err := json.NewDecoder(getResp.Body).Decode(&observed); err == nil && observed == workspace {
			return nil
		}
		return c.postWorkspace(ctx, workspace)
	}
	if getResp.StatusCode != http.StatusNotFound {
		return responseError(getResp, false)
	}

	return c.postWorkspace(ctx, workspace)
}

func (c *WorkspaceHTTPClient) postWorkspace(ctx context.Context, workspace Workspace) error {
	body, err := json.Marshal(workspace)
	if err != nil {
		return err
	}
	postResp, err := c.do(ctx, http.MethodPost, "/workspaces", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer closeResponse(postResp)
	switch postResp.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusAccepted, http.StatusNoContent, http.StatusConflict:
		return nil
	default:
		return responseError(postResp, false)
	}
}

func (c *WorkspaceHTTPClient) DeleteWorkspace(ctx context.Context, virtualRootTenantID string) error {
	if c == nil || c.baseURL == "" {
		return &WorkspaceError{Reason: ErrorReasonUnavailable, Message: "PCM address is not configured", Retryable: true}
	}

	resp, err := c.do(ctx, http.MethodDelete, "/workspaces/"+virtualRootTenantID, nil)
	if err != nil {
		return err
	}
	defer closeResponse(resp)
	switch resp.StatusCode {
	case http.StatusOK, http.StatusAccepted, http.StatusNoContent, http.StatusNotFound:
		return nil
	default:
		return responseError(resp, false)
	}
}

func (c *WorkspaceHTTPClient) do(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, classifyTransportError(err)
	}
	return resp, nil
}

func responseError(resp *http.Response, closeBody bool) error {
	if resp == nil {
		return &WorkspaceError{Reason: ErrorReasonUnavailable, Message: "PCM returned an empty response", Retryable: true}
	}
	if closeBody && resp.Body != nil {
		defer resp.Body.Close()
	}
	message := resp.Status
	if resp.Body != nil {
		if body, err := io.ReadAll(io.LimitReader(resp.Body, 4096)); err == nil && len(body) > 0 {
			message = string(body)
		}
	}

	switch resp.StatusCode {
	case http.StatusForbidden, http.StatusUnauthorized:
		return &WorkspaceError{Reason: ErrorReasonAuth, StatusCode: resp.StatusCode, Message: message, Retryable: false}
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return &WorkspaceError{Reason: ErrorReasonBadRequest, StatusCode: resp.StatusCode, Message: message, Retryable: false}
	default:
		return &WorkspaceError{
			Reason:     reasonForStatus(resp.StatusCode),
			StatusCode: resp.StatusCode,
			Message:    message,
			Retryable:  resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500,
		}
	}
}

func closeResponse(resp *http.Response) {
	if resp == nil || resp.Body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
}

func classifyTransportError(err error) error {
	var netErr net.Error
	if errors.As(err, &netErr) {
		return &WorkspaceError{Reason: ErrorReasonUnavailable, Message: err.Error(), Retryable: true}
	}
	return &WorkspaceError{Reason: ErrorReasonUnavailable, Message: err.Error(), Retryable: true}
}

func reasonForStatus(code int) ErrorReason {
	if code == http.StatusTooManyRequests || code >= 500 {
		return ErrorReasonUnavailable
	}
	return ErrorReasonUnknown
}
