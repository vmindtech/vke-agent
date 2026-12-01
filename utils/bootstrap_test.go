package utils

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// noWait makes retries immediate for the duration of a test.
func noWait(t *testing.T, attempts int) {
	t.Helper()
	prevAttempts, prevDelay := bootstrapAttempts, bootstrapRetryDelay
	bootstrapAttempts, bootstrapRetryDelay = attempts, time.Millisecond
	t.Cleanup(func() { bootstrapAttempts, bootstrapRetryDelay = prevAttempts, prevDelay })
}

// tlsServer starts an HTTPS test server and makes the package's HTTP client trust it for the duration
// of the test. Plain http is refused by the code under test, so every server here speaks TLS.
func tlsServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	prev := httpClient
	httpClient = srv.Client()
	t.Cleanup(func() { httpClient = prev })
	return srv
}

// What VKE answers a joining node and the first master with. A joining node is told how to join and
// nothing about the cluster; the first master is also told which cluster it registers and installs.
const joinAnswer = `{"data":{"rke2Token":"join-token","initialize":false,"rke2AgentType":"agent",
	"serverAddress":"hash.vke.example.com","kubeVersion":"v1.30.4+rke2r1",
	"nodeLabels":"nodegroup-name=workers","nodeTaints":"dedicated=gpu:NoSchedule"}}`

func initAnswer(change func(map[string]any)) string {
	data := map[string]any{
		"rke2Token": "join-token", "applicationCredentialId": "ac-1", "applicationCredentialSecret": "app-secret",
		"initialize": true, "rke2AgentType": "server", "serverAddress": "hash.vke.example.com", "kubeVersion": "v1.30.4+rke2r1",
		"clusterName": "demo", "clusterUuid": "cid-1", "projectUuid": "proj-1", "cloudAuthUrl": "https://identity.example.com/v3/",
		"clusterAutoscalerVersion": "3.0.0", "cloudProviderVkeVersion": "1.36.0", "clusterAgentVersion": "0.9.0",
		"loadBalancerFloatingNetworkId": "pubnet-1",
	}
	if change != nil {
		change(data)
	}
	body, err := json.Marshal(map[string]any{"data": data})
	if err != nil {
		panic(err)
	}
	return string(body)
}

// The request is the token and nothing else: no cluster in the path, no query, and a body that says
// nothing.
func TestFetchBootstrap(t *testing.T) {
	noWait(t, 3)
	var calls int32
	srv := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/node/bootstrap" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("X-Bootstrap-Token"); got != "one-time" {
			t.Errorf("X-Bootstrap-Token = %q", got)
		}
		if r.URL.RawQuery != "" {
			t.Errorf("the token must not travel in the URL: %q", r.URL.RawQuery)
		}
		// An empty JSON object, declared as JSON: a firewall on the way to VKE refuses a POST that has
		// no body, and the node cannot tell that refusal from VKE's.
		if sent, _ := io.ReadAll(r.Body); string(sent) != "{}" {
			t.Errorf("body = %q, want an empty JSON object", sent)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", got)
		}
		_, _ = io.WriteString(w, initAnswer(nil))
	}))
	defer srv.Close()

	// trailing slash on the endpoint must not produce a double slash
	got, err := FetchBootstrap(srv.URL+"/api/v1/", "one-time")
	if err != nil {
		t.Fatal(err)
	}
	want := Bootstrap{
		RKE2Token: "join-token", ApplicationCredentialID: "ac-1", ApplicationCredentialSecret: "app-secret",
		Initialize: true, RKE2AgentType: "server", ServerAddress: "hash.vke.example.com", KubeVersion: "v1.30.4+rke2r1",
		ClusterName: "demo", ClusterUUID: "cid-1", ProjectUUID: "proj-1", CloudAuthURL: "https://identity.example.com/v3/",
		ClusterAutoscalerVersion: "3.0.0", CloudProviderVkeVersion: "1.36.0", ClusterAgentVersion: "0.9.0",
		LoadBalancerFloatingNetworkID: "pubnet-1",
	}
	if *got != want {
		t.Fatalf("got %+v, want %+v", *got, want)
	}
	if n := atomic.LoadInt32(&calls); n != 1 {
		t.Fatalf("the token is single-use: expected 1 request, got %d", n)
	}
}

func TestFetchBootstrap_JoiningNodeIsToldHowToJoinAndNothingElse(t *testing.T) {
	noWait(t, 1)
	srv := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, joinAnswer)
	}))
	defer srv.Close()

	got, err := FetchBootstrap(srv.URL, "one-time")
	if err != nil {
		t.Fatal(err)
	}
	want := Bootstrap{
		RKE2Token: "join-token", RKE2AgentType: "agent", ServerAddress: "hash.vke.example.com", KubeVersion: "v1.30.4+rke2r1",
		NodeLabels: "nodegroup-name=workers", NodeTaints: "dedicated=gpu:NoSchedule",
	}
	if *got != want {
		t.Fatalf("got %+v, want %+v", *got, want)
	}
}

// VKE consumes the token only when it answers 200, so a 5xx or an unreachable VKE is worth retrying.
func TestFetchBootstrap_RetriesUntilVKEAnswers(t *testing.T) {
	noWait(t, 5)
	var calls int32
	srv := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if atomic.AddInt32(&calls, 1) < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = io.WriteString(w, joinAnswer)
	}))
	defer srv.Close()

	got, err := FetchBootstrap(srv.URL, "one-time")
	if err != nil {
		t.Fatal(err)
	}
	if got.RKE2Token != "join-token" {
		t.Fatalf("unexpected answer: %+v", *got)
	}
	if n := atomic.LoadInt32(&calls); n != 3 {
		t.Fatalf("expected 3 requests, got %d", n)
	}
}

func TestFetchBootstrap_GivesUpAfterTheLastAttempt(t *testing.T) {
	noWait(t, 3)
	var calls int32
	srv := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	if _, err := FetchBootstrap(srv.URL, "one-time"); err == nil {
		t.Fatal("expected an error")
	}
	if n := atomic.LoadInt32(&calls); n != 3 {
		t.Fatalf("expected 3 requests, got %d", n)
	}
}

// A refused token is unknown, expired or already used; asking again cannot change that.
func TestFetchBootstrap_RejectedTokenIsNotRetried(t *testing.T) {
	noWait(t, 5)
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound} {
		var calls int32
		srv := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			atomic.AddInt32(&calls, 1)
			w.WriteHeader(status)
		}))
		_, err := FetchBootstrap(srv.URL, "used")
		srv.Close()
		if err == nil {
			t.Fatalf("status %d: expected an error", status)
		}
		if status != http.StatusNotFound && !errors.Is(err, ErrBootstrapTokenRejected) {
			t.Fatalf("status %d: got %v, want ErrBootstrapTokenRejected", status, err)
		}
		if n := atomic.LoadInt32(&calls); n != 1 {
			t.Fatalf("status %d: expected 1 request, got %d", status, n)
		}
	}
}

// After a 200 the token is spent, so an answer the node cannot be set up with is final too. The node
// stops here, before it has installed anything.
func TestFetchBootstrap_UnusableAnswerIsNotRetried(t *testing.T) {
	noWait(t, 5)
	without := func(keys ...string) func(map[string]any) {
		return func(data map[string]any) {
			for _, key := range keys {
				delete(data, key)
			}
		}
	}
	set := func(key string, value any) func(map[string]any) {
		return func(data map[string]any) { data[key] = value }
	}
	for name, body := range map[string]string{
		"not json":                                `<html>gateway</html>`,
		"empty":                                   ``,
		"no rke2 token":                           initAnswer(without("rke2Token")),
		"no node type":                            initAnswer(without("rke2AgentType")),
		"a node type RKE2 does not have":          initAnswer(set("rke2AgentType", "controller")),
		"no cluster API address":                  initAnswer(without("serverAddress")),
		"first master that is an agent":           initAnswer(set("rke2AgentType", "agent")),
		"first master without a credential":       initAnswer(without("applicationCredentialSecret")),
		"first master without a cluster":          initAnswer(without("clusterUuid")),
		"first master without a cluster name":     initAnswer(without("clusterName")),
		"first master without an auth URL":        initAnswer(without("cloudAuthUrl")),
		"first master with a plain http auth URL": initAnswer(set("cloudAuthUrl", "http://identity.example.com/v3/")),
	} {
		var calls int32
		srv := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			atomic.AddInt32(&calls, 1)
			_, _ = io.WriteString(w, body)
		}))
		got, err := FetchBootstrap(srv.URL, "one-time")
		srv.Close()
		if err == nil || got != nil {
			t.Fatalf("%s: expected an error and no answer, got %+v, %v", name, got, err)
		}
		if strings.Contains(err.Error(), "app-secret") || strings.Contains(err.Error(), "join-token") {
			t.Fatalf("%s: the error carries a secret: %v", name, err)
		}
		if n := atomic.LoadInt32(&calls); n != 1 {
			t.Fatalf("%s: expected 1 request, got %d", name, n)
		}
	}
}

func TestFetchBootstrap_RequiresItsInputs(t *testing.T) {
	for _, in := range [][2]string{{"", "tok"}, {"https://vke", ""}} {
		if _, err := FetchBootstrap(in[0], in[1]); err == nil {
			t.Fatalf("expected an error for %v", in)
		}
	}
}

// Errors are logged by the caller; they must never carry the token.
func TestFetchBootstrap_ErrorsDoNotContainTheToken(t *testing.T) {
	noWait(t, 2)
	const token = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	srv := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	_, err := FetchBootstrap(srv.URL, token)
	srv.Close()
	if err == nil || strings.Contains(err.Error(), token) {
		t.Fatalf("unexpected error: %v", err)
	}

	// unreachable VKE
	_, err = FetchBootstrap(srv.URL, token)
	if err == nil || strings.Contains(err.Error(), token) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApplicationCredentialToken(t *testing.T) {
	srv := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v3/auth/tokens" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var body struct {
			Auth struct {
				Identity struct {
					Methods               []string `json:"methods"`
					ApplicationCredential struct {
						ID     string `json:"id"`
						Secret string `json:"secret"`
					} `json:"application_credential"`
				} `json:"identity"`
			} `json:"auth"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		id := body.Auth.Identity
		if len(id.Methods) != 1 || id.Methods[0] != "application_credential" || id.ApplicationCredential.ID != "ac-1" || id.ApplicationCredential.Secret != "app-secret" {
			t.Errorf("unexpected auth request: %+v", body)
		}
		w.Header().Set("X-Subject-Token", "keystone-token")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"token":{}}`)
	}))
	defer srv.Close()

	// VKE hands the node the identity API root with its version and a trailing slash
	got, err := ApplicationCredentialToken(srv.URL+"/v3/", "ac-1", "app-secret")
	if err != nil {
		t.Fatal(err)
	}
	if got != "keystone-token" {
		t.Fatalf("got %q", got)
	}
}

func TestApplicationCredentialToken_Failures(t *testing.T) {
	t.Run("credential refused", func(t *testing.T) {
		srv := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":{"message":"The request you have made requires authentication."}}`)
		}))
		defer srv.Close()
		_, err := ApplicationCredentialToken(srv.URL+"/v3/", "ac-1", "app-secret")
		if err == nil || strings.Contains(err.Error(), "app-secret") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("no token in the answer", func(t *testing.T) {
		srv := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusCreated)
		}))
		defer srv.Close()
		if _, err := ApplicationCredentialToken(srv.URL+"/v3/", "ac-1", "app-secret"); err == nil {
			t.Fatal("expected an error")
		}
	})

	t.Run("missing inputs", func(t *testing.T) {
		for _, in := range [][3]string{{"", "ac-1", "s"}, {"https://keystone/v3/", "", "s"}, {"https://keystone/v3/", "ac-1", ""}} {
			if _, err := ApplicationCredentialToken(in[0], in[1], in[2]); err == nil {
				t.Fatalf("expected an error for %v", in)
			}
		}
	})
}

func TestRequireHTTPS(t *testing.T) {
	for _, ok := range []string{"https://vke.example.com/api/v1", "HTTPS://vke.example.com", " https://10.0.0.5:8443/v3/ "} {
		if err := RequireHTTPS("endpoint", ok); err != nil {
			t.Errorf("%q: unexpected error %v", ok, err)
		}
	}
	for _, bad := range []string{"", "http://vke.example.com/api/v1", "vke.example.com", "//vke.example.com", "https://", "ftp://vke.example.com", "https:/vke"} {
		err := RequireHTTPS("endpoint", bad)
		if !errors.Is(err, ErrNotHTTPS) {
			t.Errorf("%q: got %v, want ErrNotHTTPS", bad, err)
		}
		if err != nil && bad != "" && strings.Contains(err.Error(), bad) {
			t.Errorf("%q: the URL must not be echoed in the error: %v", bad, err)
		}
	}
}

// There is no plain-http mode: the token, the join secrets and the application credential are never
// sent over a connection that is not TLS, and nothing is sent at all to find that out.
func TestSecretsAreNeverSentOverPlainHTTP(t *testing.T) {
	noWait(t, 3)
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&calls, 1)
		_, _ = io.WriteString(w, joinAnswer)
	}))
	defer srv.Close()

	if _, err := FetchBootstrap(srv.URL+"/api/v1", "one-time"); !errors.Is(err, ErrNotHTTPS) {
		t.Errorf("bootstrap: got %v, want ErrNotHTTPS", err)
	}
	if _, err := ApplicationCredentialToken(srv.URL+"/v3/", "ac-1", "app-secret"); !errors.Is(err, ErrNotHTTPS) {
		t.Errorf("application credential: got %v, want ErrNotHTTPS", err)
	}
	if err := PushRKE2Config(true, "server", "10.0.0.5", "demo", "cid-1", srv.URL+"/api/v1", "keystone-token"); !errors.Is(err, ErrNotHTTPS) {
		t.Errorf("kubeconfig push: got %v, want ErrNotHTTPS", err)
	}
	if n := atomic.LoadInt32(&calls); n != 0 {
		t.Fatalf("expected no request over plain http, got %d", n)
	}
}
