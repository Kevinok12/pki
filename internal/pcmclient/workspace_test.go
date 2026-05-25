package pcmclient

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWorkspaceHTTPClientEnsureCreatesMissingWorkspace(t *testing.T) {
	var posted Workspace
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/workspaces/root-1":
			http.NotFound(w, r)
		case r.Method == http.MethodPost && r.URL.Path == "/workspaces":
			if err := json.NewDecoder(r.Body).Decode(&posted); err != nil {
				t.Fatal(err)
			}
			w.WriteHeader(http.StatusCreated)
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	workspace := Workspace{
		VirtualRootTenantID: "root-1",
		TenantID:            "tenant-1",
		ServerID:            "server-1",
		ServerFQDN:          "server.example.com",
		ServerPort:          443,
	}
	err := NewWorkspaceHTTPClient(server.URL).EnsureWorkspace(t.Context(), workspace)
	if err != nil {
		t.Fatalf("EnsureWorkspace returned error: %v", err)
	}
	if posted != workspace {
		t.Fatalf("posted workspace mismatch: %#v", posted)
	}
}

func TestWorkspaceHTTPClientEnsureTreatsExistingWorkspaceAsSuccess(t *testing.T) {
	postCalled := false
	workspace := Workspace{VirtualRootTenantID: "root-1"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			postCalled = true
		}
		_ = json.NewEncoder(w).Encode(workspace)
	}))
	defer server.Close()

	err := NewWorkspaceHTTPClient(server.URL).EnsureWorkspace(t.Context(), workspace)
	if err != nil {
		t.Fatalf("EnsureWorkspace returned error: %v", err)
	}
	if postCalled {
		t.Fatal("POST should not be called when GET succeeds")
	}
}

func TestWorkspaceHTTPClientEnsureUpdatesChangedWorkspace(t *testing.T) {
	var postCalled bool
	desired := Workspace{
		VirtualRootTenantID: "root-1",
		TenantID:            "tenant-1",
		ServerID:            "server-1",
		ServerFQDN:          "new.example.com",
		ServerPort:          443,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(Workspace{
				VirtualRootTenantID: "root-1",
				TenantID:            "tenant-1",
				ServerID:            "server-1",
				ServerFQDN:          "old.example.com",
				ServerPort:          443,
			})
		case http.MethodPost:
			postCalled = true
			var posted Workspace
			if err := json.NewDecoder(r.Body).Decode(&posted); err != nil {
				t.Fatal(err)
			}
			if posted != desired {
				t.Fatalf("posted workspace mismatch: %#v", posted)
			}
			w.WriteHeader(http.StatusOK)
		default:
			t.Fatalf("unexpected method %s", r.Method)
		}
	}))
	defer server.Close()

	if err := NewWorkspaceHTTPClient(server.URL).EnsureWorkspace(t.Context(), desired); err != nil {
		t.Fatalf("EnsureWorkspace returned error: %v", err)
	}
	if !postCalled {
		t.Fatal("POST should be called when observed workspace differs")
	}
}

func TestWorkspaceHTTPClientClassifiesForbidden(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("no access"))
	}))
	defer server.Close()

	err := NewWorkspaceHTTPClient(server.URL).EnsureWorkspace(t.Context(), Workspace{VirtualRootTenantID: "root-1"})
	workspaceErr, ok := err.(*WorkspaceError)
	if !ok {
		t.Fatalf("expected WorkspaceError, got %T", err)
	}
	if workspaceErr.Reason != ErrorReasonAuth || workspaceErr.Retryable {
		t.Fatalf("unexpected error classification: %#v", workspaceErr)
	}
}

func TestWorkspaceHTTPClientDeleteTreatsNotFoundAsSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/workspaces/root-1" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	err := NewWorkspaceHTTPClient(server.URL).DeleteWorkspace(t.Context(), "root-1")
	if err != nil {
		t.Fatalf("DeleteWorkspace returned error: %v", err)
	}
}
