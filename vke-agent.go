package main

import (
	"fmt"
	"os"

	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/vmindtech/vke-agent/models"
	"github.com/vmindtech/vke-agent/utils"
)

var config models.Config

var rootCmd = &cobra.Command{
	Use:   "vke-agent",
	Short: "Simple command line tool for setting up Kubernetes clusters.",
	Long: `vke-agent is a simple command line tool for setting up Kubernetes clusters.
With this tool, you can quickly provision both master and worker nodes.`,
	Run: func(cmd *cobra.Command, args []string) {

		if err := cmd.Flags().Parse(args); err != nil {
			logrus.Error("Parsing flags error:", err)
			return
		}

		// The command line comes from the node's user data, which Nova keeps and serves from the
		// metadata service for the life of the instance. It says where VKE is and carries a single-use
		// token, and nothing else: not which cluster this is, not what the node is, and no secret.
		// All of that comes back for the token, over HTTPS.
		if err := utils.RequireHTTPS("--vkeAPIEndpoint", config.RKE2AgentVKEAPIEndpoint); err != nil {
			logrus.Error("Node bootstrap error:", err)
			return
		}

		// First of all, while nothing else runs on the node: the token is single-use and short-lived.
		bootstrap, err := utils.FetchBootstrap(config.RKE2AgentVKEAPIEndpoint, config.BootstrapToken)
		if err != nil {
			logrus.Error("Node bootstrap error:", err)
			return
		}
		applyBootstrap(&config, bootstrap)
		logrus.Info("Node bootstrap completed.")

		if err := utils.UpdateSystem(); err != nil {
			logrus.Error("System update error:", err)
			return
		}

		if err := utils.CreateDirectory("/etc/rancher/rke2"); err != nil {
			logrus.Error("Indexing error:", err)
			return
		}
		if err := utils.RKE2Config(
			config.Initialize,
			config.ServerAddress,
			config.RKE2AgentType,
			config.RKE2Token,
			config.TLSSan,
			config.RKE2NodeLabel,
			config.RKE2NodeTaints,
		); err != nil {
			logrus.Error("Config creation error:", err)
			return
		}

		if err := utils.RKE2Install(config.Kubeversion, config.RKE2AgentType); err != nil {
			logrus.Error("RKE2 installation error:", err)
			return
		}

		if err := utils.RKE2ServiceEnable(config.RKE2AgentType); err != nil {
			logrus.Error("Service enabled error:", err)
			return
		}
		if err := utils.RKE2ServiceStart(config.RKE2AgentType); err != nil {
			logrus.Error("Service initialization error:", err)
			return
		}
		if config.Initialize {
			// No Keystone token is handed to the node: the kubeconfig push is authorized by the
			// cluster's own application credential.
			vkeAPIAuthToken, err := utils.ApplicationCredentialToken(config.VkeCloudAuthURL, config.ApplicationCredentialID, config.ApplicationCredentialKey)
			if err != nil {
				logrus.Error("Application credential authentication error:", err)
				return
			}
			err = utils.PushRKE2Config(
				config.Initialize,
				config.RKE2AgentType,
				config.ServerAddress,
				config.RKE2ClusterName,
				config.RKE2ClusterUUID,
				config.RKE2AgentVKEAPIEndpoint,
				vkeAPIAuthToken,
			)
			if err != nil {
				logrus.Error("RKE2 config push error:", err)
				return
			}
			err = utils.DeployHelmCharts(
				config.RKE2ClusterUUID,
				config.RKE2ClusterProjectUUID,
				config.RKE2ClusterName,
				config.VkeCloudAuthURL,
				config.ApplicationCredentialID,
				config.ApplicationCredentialKey,
				config.CloudProviderVkeVersion,
				config.ClusterAutoscalerVersion,
				config.ClusterAgentVersion,
				config.RKE2AgentVKEAPIEndpoint,
				config.LoadBalancerFloatingNetworkID,
			)
			if err != nil {
				logrus.Error("Helm chart deployment error:", err)
				return
			}
			logrus.Info("RKE2 config pushed.")
		} else {
			logrus.Info("RKE2 config not pushed.")
		}
		logrus.Info("Process completed.")
	},
}

// applyBootstrap fills the node's configuration from VKE's answer. None of it has a flag: whatever is on
// the command line stays readable from the metadata service for as long as the instance exists.
func applyBootstrap(cfg *models.Config, b *utils.Bootstrap) {
	cfg.Initialize = b.Initialize
	cfg.RKE2AgentType = b.RKE2AgentType
	cfg.ServerAddress = b.ServerAddress
	cfg.TLSSan = b.ServerAddress
	cfg.Kubeversion = b.KubeVersion
	cfg.RKE2NodeLabel = b.NodeLabels
	cfg.RKE2NodeTaints = b.NodeTaints
	cfg.RKE2Token = b.RKE2Token
	cfg.ApplicationCredentialID = b.ApplicationCredentialID
	cfg.ApplicationCredentialKey = b.ApplicationCredentialSecret
	cfg.RKE2ClusterName = b.ClusterName
	cfg.RKE2ClusterUUID = b.ClusterUUID
	cfg.RKE2ClusterProjectUUID = b.ProjectUUID
	cfg.VkeCloudAuthURL = b.CloudAuthURL
	cfg.ClusterAutoscalerVersion = b.ClusterAutoscalerVersion
	cfg.ClusterAgentVersion = b.ClusterAgentVersion
	cfg.CloudProviderVkeVersion = b.CloudProviderVkeVersion
	cfg.LoadBalancerFloatingNetworkID = b.LoadBalancerFloatingNetworkID
}

func init() {
	rootCmd.PersistentFlags().StringVar(&config.RKE2AgentVKEAPIEndpoint, "vkeAPIEndpoint", "", "VKE API endpoint, https only (required)")
	rootCmd.PersistentFlags().StringVar(&config.BootstrapToken, "bootstrapToken", "", "Single-use token traded with the VKE API, over HTTPS, for everything the node needs to join its cluster (required)")

	rootCmd.SetHelpCommand(&cobra.Command{Use: "no-help-flag"})
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
