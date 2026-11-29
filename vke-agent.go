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

		// The join secrets are never passed on the command line: the command line comes from the
		// node's user data, which Nova keeps and serves from the metadata service for the life of the
		// instance. The only way to get them is the single-use bootstrap token, over HTTPS.
		if err := utils.RequireHTTPS("--rke2AgentVKEAPIEndpoint", config.RKE2AgentVKEAPIEndpoint); err != nil {
			logrus.Error("Node bootstrap error:", err)
			return
		}
		if config.Initialize {
			// The first master sends the application credential to this URL.
			if err := utils.RequireHTTPS("--vkeCloudAuthURL", config.VkeCloudAuthURL); err != nil {
				logrus.Error("Node bootstrap error:", err)
				return
			}
		}

		// First of all, while nothing else runs on the node: the token is single-use and short-lived.
		secrets, err := utils.FetchBootstrapSecrets(config.RKE2AgentVKEAPIEndpoint, config.RKE2ClusterUUID, config.BootstrapToken)
		if err != nil {
			logrus.Error("Node bootstrap error:", err)
			return
		}
		config.RKE2Token = secrets.RKE2Token
		config.ApplicationCredentialID = secrets.ApplicationCredentialID
		config.ApplicationCredentialKey = secrets.ApplicationCredentialSecret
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

func init() {
	rootCmd.PersistentFlags().StringVar(&config.ServerAddress, "serverAddress", "", "Server Address (required)")
	rootCmd.PersistentFlags().StringVar(&config.Kubeversion, "kubeversion", "", "Kube Version (required)")
	rootCmd.PersistentFlags().StringVar(&config.TLSSan, "tlsSan", "", "TLS San (required)")
	rootCmd.PersistentFlags().BoolVar(&config.Initialize, "initialize", false, "Initialize (required)")
	rootCmd.PersistentFlags().StringVar(&config.RKE2AgentType, "rke2AgentType", "", "Type (required)")
	rootCmd.PersistentFlags().StringVar(&config.RKE2NodeLabel, "rke2NodeLabel", "", "Node Label (required)")
	rootCmd.PersistentFlags().StringVar(&config.RKE2NodeTaints, "rke2NodeTaints", "", "Node Taints (optional)")
	rootCmd.PersistentFlags().StringVar(&config.RKE2ClusterName, "rke2ClusterName", "", "Cluster Name (required)")
	rootCmd.PersistentFlags().StringVar(&config.RKE2ClusterUUID, "rke2ClusterUUID", "", "Cluster UUID (required)")
	rootCmd.PersistentFlags().StringVar(&config.RKE2ClusterProjectUUID, "rke2ClusterProjectUUID", "", "Cluster Project UUID (required)")
	rootCmd.PersistentFlags().StringVar(&config.RKE2AgentVKEAPIEndpoint, "rke2AgentVKEAPIEndpoint", "", "VKE API Endpoint, https only (required)")
	rootCmd.PersistentFlags().StringVar(&config.VkeCloudAuthURL, "vkeCloudAuthURL", "", "Vmind Cloud Auth URL, https only (required)")
	rootCmd.PersistentFlags().StringVar(&config.ClusterAutoscalerVersion, "clusterAutoscalerVersion", "", "Cluster Autoscaler Version (required)")
	rootCmd.PersistentFlags().StringVar(&config.ClusterAgentVersion, "clusterAgentVersion", "", "Cluster Agent Version (required)")
	rootCmd.PersistentFlags().StringVar(&config.CloudProviderVkeVersion, "cloudProviderVkeVersion", "", "Cloud Provider VKE Version (required)")
	rootCmd.PersistentFlags().StringVar(&config.LoadBalancerFloatingNetworkID, "loadBalancerFloatingNetworkID", "", "LoadBalancer Floating Network ID (required)")
	rootCmd.PersistentFlags().StringVar(&config.BootstrapToken, "bootstrapToken", "", "Single-use token traded with the VKE API, over HTTPS, for the RKE2 token and, on the first master, the application credential (required)")

	rootCmd.SetHelpCommand(&cobra.Command{Use: "no-help-flag"})
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
