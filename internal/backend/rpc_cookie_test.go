package backend

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func writeCookieFile(t *testing.T, dir, content string) string {
	t.Helper()
	f, err := os.CreateTemp(dir, ".cookie-*")
	if err != nil {
		t.Fatalf("create cookie file: %v", err)
	}
	path := f.Name()
	if _, err := f.WriteString(content); err != nil {
		_ = f.Close()
		t.Fatalf("write cookie file: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close cookie file: %v", err)
	}
	return path
}

func cookieTestBackend(server *httptest.Server, rpcCfg *RPCConfig) *RPCBackend {
	return &RPCBackend{
		config: &BackendConfig{
			Type:    BackendTypeRPC,
			Network: "testnet",
			RPC:     rpcCfg,
		},
		baseURL:   server.URL,
		client:    server.Client(),
		connected: true,
	}
}

func TestRPCBackend_CookieFileAuth(t *testing.T) {
	var gotUser, gotPass string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser, gotPass, _ = r.BasicAuth()
		user, pass, ok := r.BasicAuth()
		if !ok || user != "__cookie__" || pass != "cookiesecret123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req rpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		result, _ := json.Marshal(map[string]interface{}{"chain": "testnet4"})
		_ = json.NewEncoder(w).Encode(rpcResponse{ID: req.ID, Result: result})
	}))
	defer server.Close()

	cookiePath := writeCookieFile(t, t.TempDir(), "  __cookie__:cookiesecret123  \n")
	b := cookieTestBackend(server, &RPCConfig{
		Username:   "wronguser",
		Password:   "wrongpass",
		CookieFile: cookiePath,
	})

	result, err := b.callRPC("getblockchaininfo", nil)
	if err != nil {
		t.Fatalf("callRPC with cookie failed: %v", err)
	}
	if gotUser != "__cookie__" || gotPass != "cookiesecret123" {
		t.Fatalf("server got credentials %q/%q, want cookie credentials", gotUser, gotPass)
	}
	if !strings.Contains(string(result), "testnet4") {
		t.Fatalf("unexpected result: %s", result)
	}
}

func TestRPCBackend_CookieFileUsedOnConnect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "__cookie__" || pass != "connectsecret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req rpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		var result interface{}
		switch req.Method {
		case "getblockchaininfo":
			result = map[string]interface{}{"chain": "testnet4", "initialblockdownload": false}
		case "getnetworkinfo":
			result = map[string]interface{}{"subversion": "/Satoshi:27.0.0/", "version": 270000}
		default:
			t.Fatalf("unexpected method %s", req.Method)
		}
		data, _ := json.Marshal(result)
		_ = json.NewEncoder(w).Encode(rpcResponse{ID: req.ID, Result: data})
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse server url: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}
	cookiePath := writeCookieFile(t, t.TempDir(), "__cookie__:connectsecret")
	b, err := NewRPCBackend(&BackendConfig{
		Type:    BackendTypeRPC,
		Network: "testnet",
		RPC: &RPCConfig{
			Host:       u.Hostname(),
			Port:       port,
			Username:   "wrong",
			Password:   "wrong",
			CookieFile: cookiePath,
		},
	})
	if err != nil {
		t.Fatalf("NewRPCBackend: %v", err)
	}
	if err := b.Connect(); err != nil {
		t.Fatalf("Connect with cookie failed: %v", err)
	}
	defer func() { _ = b.Disconnect() }()
}

func TestRPCBackend_UsernamePasswordWithoutCookie(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "testuser" || pass != "testpass" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req rpcRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		result, _ := json.Marshal(true)
		_ = json.NewEncoder(w).Encode(rpcResponse{ID: req.ID, Result: result})
	}))
	defer server.Close()

	b := cookieTestBackend(server, &RPCConfig{Username: "testuser", Password: "testpass"})
	if _, err := b.callRPC("getblockchaininfo", nil); err != nil {
		t.Fatalf("callRPC with username/password failed: %v", err)
	}
}

func TestRPCBackend_CookieRereadAfter401(t *testing.T) {
	var requests atomic.Int32
	cookiePath := writeCookieFile(t, t.TempDir(), "__cookie__:oldsecret\n")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "__cookie__" || pass != "newsecret" {
			// Core rewrote the cookie after restarting.
			requests.Add(1)
			_ = os.WriteFile(cookiePath, []byte("__cookie__:newsecret\n"), 0o600)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		requests.Add(1)
		var req rpcRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		result, _ := json.Marshal(map[string]interface{}{"ok": true})
		_ = json.NewEncoder(w).Encode(rpcResponse{ID: req.ID, Result: result})
	}))
	defer server.Close()

	b := cookieTestBackend(server, &RPCConfig{CookieFile: cookiePath})
	if _, err := b.callRPC("getblockchaininfo", nil); err != nil {
		t.Fatalf("callRPC after cookie rotation failed: %v", err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("got %d requests, want 2 (initial 401 and retry)", got)
	}
}

func TestRPCBackend_CookieFileErrors(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.cookie")
	empty := writeCookieFile(t, dir, "")
	oversize := writeCookieFile(t, dir, "__cookie__:"+strings.Repeat("a", maxCookieFileSize))
	noColon := writeCookieFile(t, dir, "supersecretwithoutcolon")
	emptyUser := writeCookieFile(t, dir, ":secretpass")
	emptyPass := writeCookieFile(t, dir, "__cookie__:")

	cases := []struct {
		name string
		path string
	}{
		{"missing", missing},
		{"empty", empty},
		{"oversize", oversize},
		{"invalid format", noColon},
		{"empty username", emptyUser},
		{"empty password", emptyPass},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := readCookieFile(tc.path)
			if err == nil {
				t.Fatalf("expected error for %s cookie file", tc.name)
			}
			if !strings.HasPrefix(err.Error(), "can't read Bitcoin Core cookie file "+tc.path+": ") {
				t.Fatalf("unexpected error: %v", err)
			}
			if strings.Contains(err.Error(), "supersecret") || strings.Contains(err.Error(), "secretpass") {
				t.Fatalf("error leaked cookie contents: %v", err)
			}
		})
	}
}

func TestRPCBackend_CookiePathHomeExpansion(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	bitcoinDir := filepath.Join(home, ".bitcoin")
	if err := os.MkdirAll(bitcoinDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bitcoinDir, ".cookie"), []byte("__cookie__:homes"), 0o600); err != nil {
		t.Fatalf("write cookie: %v", err)
	}
	user, pass, err := readCookieFile("~/.bitcoin/.cookie")
	if err != nil {
		t.Fatalf("readCookieFile: %v", err)
	}
	if user != "__cookie__" || pass != "homes" {
		t.Fatalf("got %q/%q, want cookie credentials", user, pass)
	}
}

func TestRPCBackend_CookieAuthFailureDoesNotLeakSecret(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	cookiePath := writeCookieFile(t, t.TempDir(), "__cookie__:topsecretcookievalue")
	b := cookieTestBackend(server, &RPCConfig{CookieFile: cookiePath})
	_, err := b.callRPC("getblockchaininfo", nil)
	if err == nil {
		t.Fatal("expected authentication error")
	}
	if strings.Contains(err.Error(), "topsecretcookievalue") {
		t.Fatalf("error leaked cookie secret: %v", err)
	}
}
