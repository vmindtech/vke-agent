package main

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/vmindtech/vke-agent/models"
	"github.com/vmindtech/vke-agent/utils"
)

// A flag's value comes from the node's user data, which Nova keeps and serves from the metadata service
// for the life of the instance. The command line therefore says where VKE is and carries the single-use
// bootstrap token, and has no other flag: nothing names the cluster, nothing describes the node, and
// join secrets have no flag either.
func TestTheCommandLineHasTwoFlags(t *testing.T) {
	var names []string
	for _, line := range strings.Split(rootCmd.PersistentFlags().FlagUsages(), "\n") {
		if fields := strings.Fields(line); len(fields) > 0 && strings.HasPrefix(fields[0], "--") {
			names = append(names, strings.TrimPrefix(fields[0], "--"))
		}
	}
	sort.Strings(names)
	if want := []string{"bootstrapToken", "vkeAPIEndpoint"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("flags = %v, want %v", names, want)
	}

	for _, gone := range []string{
		"rke2Token", "rke2AgentVKEAPIAuthToken", "applicationCredentialID", "applicationCredentialKey",
		"rke2ClusterUUID", "rke2ClusterName", "rke2ClusterProjectUUID", "serverAddress", "tlsSan", "kubeversion",
		"initialize", "rke2AgentType", "rke2NodeLabel", "rke2NodeTaints", "vkeCloudAuthURL",
		"clusterAutoscalerVersion", "clusterAgentVersion", "cloudProviderVkeVersion", "loadBalancerFloatingNetworkID",
		"rke2AgentVKEAPIEndpoint",
	} {
		if rootCmd.PersistentFlags().Lookup(gone) != nil {
			t.Errorf("--%s must not exist", gone)
		}
	}
}

// Everything the node is set up with comes from VKE's answer; the two values from the command line are
// left as they were.
func TestApplyBootstrapFillsTheConfigurationFromVKEsAnswer(t *testing.T) {
	cfg := models.Config{RKE2AgentVKEAPIEndpoint: "https://vke.example.com/api/v1", BootstrapToken: "one-time"}

	applyBootstrap(&cfg, &utils.Bootstrap{
		RKE2Token: "join-token", ApplicationCredentialID: "ac-1", ApplicationCredentialSecret: "app-secret",
		Initialize: true, RKE2AgentType: "server", ServerAddress: "hash.vke.example.com", KubeVersion: "v1.30.4+rke2r1",
		NodeLabels: "nodegroup-name=masters", NodeTaints: "dedicated=cp:NoSchedule",
		ClusterName: "demo", ClusterUUID: "cid-1", ProjectUUID: "proj-1", CloudAuthURL: "https://identity.example.com/v3/",
		ClusterAutoscalerVersion: "3.0.0", CloudProviderVkeVersion: "1.36.0", ClusterAgentVersion: "0.9.0",
		LoadBalancerFloatingNetworkID: "pubnet-1",
	})

	want := models.Config{
		RKE2AgentVKEAPIEndpoint: "https://vke.example.com/api/v1", BootstrapToken: "one-time",
		ServerAddress: "hash.vke.example.com", TLSSan: "hash.vke.example.com", Kubeversion: "v1.30.4+rke2r1", Initialize: true,
		RKE2Token: "join-token", RKE2AgentType: "server",
		RKE2NodeLabel: "nodegroup-name=masters", RKE2NodeTaints: "dedicated=cp:NoSchedule",
		RKE2ClusterName: "demo", RKE2ClusterUUID: "cid-1", RKE2ClusterProjectUUID: "proj-1",
		VkeCloudAuthURL:          "https://identity.example.com/v3/",
		ClusterAutoscalerVersion: "3.0.0", ClusterAgentVersion: "0.9.0", CloudProviderVkeVersion: "1.36.0",
		ApplicationCredentialID: "ac-1", ApplicationCredentialKey: "app-secret",
		LoadBalancerFloatingNetworkID: "pubnet-1",
	}
	if cfg != want {
		t.Fatalf("got  %+v\nwant %+v", cfg, want)
	}
}
