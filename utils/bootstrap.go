package utils

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
)

// Bootstrap is everything a node needs to join its cluster. VKE hands it out once, in exchange for the
// single-use token in the node's user data, so none of it has to be written into user data: Nova keeps
// user data for the life of the instance and serves it to anything on the node that asks. User data holds
// the token and where to redeem it, and says nothing about the cluster or the node.
type Bootstrap struct {
	RKE2Token string `json:"rke2Token"`
	// Set only for the first master, which installs the components that use the credential.
	ApplicationCredentialID     string `json:"applicationCredentialId"`
	ApplicationCredentialSecret string `json:"applicationCredentialSecret"`

	// What the node is and how it joins. Initialize is true for the first master only.
	Initialize    bool   `json:"initialize"`
	RKE2AgentType string `json:"rke2AgentType"`
	ServerAddress string `json:"serverAddress"`
	KubeVersion   string `json:"kubeVersion"`
	// Comma-separated, the way RKE2 takes them.
	NodeLabels string `json:"nodeLabels"`
	NodeTaints string `json:"nodeTaints"`

	// Set only for the first master, which registers the cluster with VKE and installs its components.
	// A joining node is not told which cluster it is in.
	ClusterName                   string `json:"clusterName"`
	ClusterUUID                   string `json:"clusterUuid"`
	ProjectUUID                   string `json:"projectUuid"`
	CloudAuthURL                  string `json:"cloudAuthUrl"`
	ClusterAutoscalerVersion      string `json:"clusterAutoscalerVersion"`
	CloudProviderVkeVersion       string `json:"cloudProviderVkeVersion"`
	ClusterAgentVersion           string `json:"clusterAgentVersion"`
	LoadBalancerFloatingNetworkID string `json:"loadBalancerFloatingNetworkId"`
}

// check tells whether the answer is enough to set the node up. It is looked at once, when the token is
// already spent, so that a node with an unusable answer stops here and not half way through its
// installation.
func (b *Bootstrap) check() error {
	if b.RKE2Token == "" {
		return errors.New("bootstrap response has no RKE2 token")
	}
	if b.RKE2AgentType != "server" && b.RKE2AgentType != "agent" {
		return errors.New("bootstrap response does not say whether the node is an RKE2 server or agent")
	}
	if strings.TrimSpace(b.ServerAddress) == "" {
		return errors.New("bootstrap response has no cluster API address")
	}
	if !b.Initialize {
		return nil
	}
	if b.RKE2AgentType != "server" {
		return errors.New("bootstrap response makes an RKE2 agent the first node of the cluster")
	}
	if b.ClusterUUID == "" || b.ClusterName == "" {
		return errors.New("bootstrap response does not name the cluster the first master registers")
	}
	if b.ApplicationCredentialID == "" || b.ApplicationCredentialSecret == "" {
		return errors.New("bootstrap response has no application credential for the first master")
	}
	// The first master sends the application credential to this URL.
	return RequireHTTPS("the cloud auth URL", b.CloudAuthURL)
}

// ErrBootstrapTokenRejected means VKE refused the token: it is unknown, expired or already used.
// Retrying cannot help.
var ErrBootstrapTokenRejected = errors.New("bootstrap token rejected by VKE")

// A node may come up before VKE is reachable from it, so failures that are not a refusal are retried
// for a few minutes. Variables so tests do not have to wait.
var (
	bootstrapAttempts   = 20
	bootstrapRetryDelay = 15 * time.Second
	httpClient          = &http.Client{Timeout: 30 * time.Second}
)

// maxResponseBytes bounds what is read from VKE or Keystone; both answers are small.
const maxResponseBytes = 1 << 20

// ErrNotHTTPS means a URL the node would send a secret to is not an https URL. There is no way to
// allow plain http, in any environment: the bootstrap token, the join secrets, the application
// credential and the kubeconfig all travel over these URLs.
var ErrNotHTTPS = errors.New("not an https URL")

// RequireHTTPS returns ErrNotHTTPS unless rawURL is an absolute https URL. name says which value it is;
// the URL itself is left out of the error.
func RequireHTTPS(name, rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("%s: %w", name, ErrNotHTTPS)
	}
	return nil
}

// FetchBootstrap trades the node's bootstrap token for everything the node needs to join its cluster. The
// token is all the node presents: it names no cluster, VKE knows which one the token was issued for. The
// token is consumed by the first successful call, so this runs once, before anything else on the node.
func FetchBootstrap(vkeAPIEndpoint, bootstrapToken string) (*Bootstrap, error) {
	if vkeAPIEndpoint == "" || bootstrapToken == "" {
		return nil, errors.New("bootstrap needs the VKE API endpoint and the bootstrap token")
	}
	if err := RequireHTTPS("the VKE API endpoint", vkeAPIEndpoint); err != nil {
		return nil, err
	}
	target := strings.TrimRight(vkeAPIEndpoint, "/") + "/node/bootstrap"

	var lastErr error
	for attempt := 1; attempt <= bootstrapAttempts; attempt++ {
		bootstrap, retry, err := fetchBootstrapOnce(target, bootstrapToken)
		if err == nil {
			return bootstrap, nil
		}
		if !retry {
			return nil, err
		}
		lastErr = err
		logrus.Warnf("Node bootstrap attempt %d/%d failed: %v", attempt, bootstrapAttempts, err)
		if attempt < bootstrapAttempts {
			time.Sleep(bootstrapRetryDelay)
		}
	}
	return nil, fmt.Errorf("node bootstrap failed after %d attempts: %w", bootstrapAttempts, lastErr)
}

func fetchBootstrapOnce(target, bootstrapToken string) (bootstrap *Bootstrap, retry bool, err error) {
	// The token is all the request says. It still has a body, an empty JSON object: a POST without one
	// is refused by a web application firewall on the way to VKE (Cloudflare answers 403), and the node
	// would take that answer for VKE refusing its token.
	r, err := http.NewRequest(http.MethodPost, target, strings.NewReader("{}"))
	if err != nil {
		return nil, false, err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Bootstrap-Token", bootstrapToken)

	resp, err := httpClient.Do(r)
	if err != nil {
		// Not reached, or no answer: VKE consumes the token only when it answers 200.
		return nil, true, err
	}
	defer resp.Body.Close()
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))

	switch {
	case resp.StatusCode == http.StatusOK:
		// handled below
	case resp.StatusCode >= 500:
		return nil, true, fmt.Errorf("VKE answered %d", resp.StatusCode)
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, false, ErrBootstrapTokenRejected
	default:
		return nil, false, fmt.Errorf("VKE answered %d to the bootstrap request", resp.StatusCode)
	}

	// From here the token is spent: a second request would be refused, so nothing below is retried.
	if readErr != nil {
		return nil, false, fmt.Errorf("read bootstrap response: %w", readErr)
	}
	var envelope struct {
		Data Bootstrap `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, false, fmt.Errorf("decode bootstrap response: %w", err)
	}
	if err := envelope.Data.check(); err != nil {
		return nil, false, err
	}
	return &envelope.Data, false, nil
}

// ApplicationCredentialToken gets a Keystone token for the cluster's own application credential. The
// first master uses it to push the kubeconfig to VKE, so no Keystone token has to be handed to the node.
func ApplicationCredentialToken(authURL, applicationCredentialID, applicationCredentialSecret string) (string, error) {
	if authURL == "" || applicationCredentialID == "" || applicationCredentialSecret == "" {
		return "", errors.New("the auth URL and the application credential are required to get a token")
	}
	if err := RequireHTTPS("the auth URL", authURL); err != nil {
		return "", err
	}

	var reqBody struct {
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
	reqBody.Auth.Identity.Methods = []string{"application_credential"}
	reqBody.Auth.Identity.ApplicationCredential.ID = applicationCredentialID
	reqBody.Auth.Identity.ApplicationCredential.Secret = applicationCredentialSecret
	data, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	// authURL is the identity API root, version included (".../v3/").
	r, err := http.NewRequest(http.MethodPost, strings.TrimRight(authURL, "/")+"/auth/tokens", bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	r.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(r)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))

	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("application credential authentication failed with status %d", resp.StatusCode)
	}
	token := resp.Header.Get("X-Subject-Token")
	if token == "" {
		return "", errors.New("identity service returned no X-Subject-Token")
	}
	return token, nil
}
