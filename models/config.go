package models

type Config struct {
	ServerAddress string
	Kubeversion   string
	TLSSan        string
	Initialize    bool
	// RKE2Token and the application credential come from the bootstrap exchange, never from a flag.
	RKE2Token                     string
	RKE2AgentType                 string
	RKE2NodeLabel                 string
	RKE2NodeTaints                string
	RKE2ClusterName               string
	RKE2ClusterUUID               string
	RKE2ClusterProjectUUID        string
	RKE2AgentVKEAPIEndpoint       string
	VkeCloudAuthURL               string
	ClusterAutoscalerVersion      string
	ClusterAgentVersion           string
	CloudProviderVkeVersion       string
	ApplicationCredentialID       string
	ApplicationCredentialKey      string
	LoadBalancerFloatingNetworkID string
	BootstrapToken                string
}
