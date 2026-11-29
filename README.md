<a name="readme-top"></a>

[![Contributors][contributors-shield]][contributors-url]
[![Forks][forks-shield]][forks-url]
[![Stargazers][stars-shield]][stars-url]
[![Issues][issues-shield]][issues-url]
[![MIT License][license-shield]][license-url]



<!-- PROJECT LOGO -->
<br />
<div align="center">

  <h3 align="center">VKE-AGENT</h3>

  <p align="center">
    Simple command line tool for setting up Kubernetes clusters. With this tool you can quickly provision both master and worker nodes.
    <br />
  </p>
</div>

## Getting Started

Follow these steps to get started with using `vke-agent`.

### Prerequisites

The following prerequisites are required for the project to be used:

- `curl` command
- A user account with `sudo` privileges

### Installation

Follow these steps to build and run the project:

1. Clone this repository:

   ```bash
   git clone https://github.com/vmindtech/vke-agent
   cd vke-agent
  

2. Build the project
   ```bash
    env GOOS=linux GOARCH=amd64 go build .
    ```
3. Use the vke-agent command to create Kubernetes nodes. The first master:
   ```bash
    ./vke-agent --initialize=true --rke2AgentType=server --bootstrapToken={{.bootstrapToken}} --serverAddress={{.serverAddress}} --kubeversion={{.kubeVersion}} --tlsSan={{.serverAddress}} --rke2ClusterName={{.clusterName}} --rke2ClusterUUID={{.clusterUUID}} --rke2ClusterProjectUUID={{.projectUUID}} --rke2AgentVKEAPIEndpoint={{.vkeAPIEndpoint}} --rke2NodeLabel={{.rke2NodeLabel}} --vkeCloudAuthURL={{.vkeCloudAuthURL}} --clusterAutoscalerVersion={{.clusterAutoscalerVersion}} --clusterAgentVersion={{.clusterAgentVersion}} --cloudProviderVkeVersion={{.cloudProviderVkeVersion}} --loadBalancerFloatingNetworkID={{.loadBalancerFloatingNetworkID}}
    ```
   Every other node:
   ```bash
    ./vke-agent --initialize=false --rke2AgentType={{.rke2AgentType}} --bootstrapToken={{.bootstrapToken}} --serverAddress={{.serverAddress}} --kubeversion={{.kubeVersion}} --tlsSan={{.serverAddress}} --rke2ClusterName={{.clusterName}} --rke2ClusterUUID={{.clusterUUID}} --rke2AgentVKEAPIEndpoint={{.vkeAPIEndpoint}} --rke2NodeLabel={{.rke2NodeLabel}} --rke2NodeTaints={{.rke2NodeTaints}}
    ```

### Bootstrap token

The agent takes no secret on its command line. A node's command line comes from its user data, which Nova keeps for as long as the instance exists and serves from the metadata service to anything on the node that asks. There is no `--rke2Token`, `--rke2AgentVKEAPIAuthToken`, `--applicationCredentialID` or `--applicationCredentialKey` flag; the single-use `--bootstrapToken` is the only way to get those values.

- Before anything else, the agent calls `POST <rke2AgentVKEAPIEndpoint>/cluster/<rke2ClusterUUID>/bootstrap` with the token in the `X-Bootstrap-Token` header and receives the RKE2 token. The first master (`--initialize=true`) also receives the application credential.
- The token works once. If VKE refuses it, the agent stops; if VKE cannot be reached or answers with a server error, the agent retries for about five minutes.
- The first master gets its own Keystone token from the application credential (`<vkeCloudAuthURL>/auth/tokens`) to push the kubeconfig.
- `--rke2AgentVKEAPIEndpoint` has to be an `https` URL, and so does `--vkeCloudAuthURL` on the first master. The agent stops before it sends anything if one of them is not. No setting allows plain `http`, in test environments either.

VKE writes `--bootstrapToken` for every node it creates. A VKE build that still passes the removed flags needs a vke-agent release from before this change.

<!-- LICENSE -->
## License

Distributed under the APACHE-2.0 License. See `LICENSE` for more information.


[contributors-shield]: https://img.shields.io/github/contributors/vmindtech/vke-agent?style=for-the-badge
[contributors-url]: https://github.com/vmindtech/vke-agent/graphs/contributors
[forks-shield]: https://img.shields.io/github/forks/vmindtech/vke-agent?style=for-the-badge
[forks-url]: https://github.com/vmindtech/vke-agent/network/members
[stars-shield]: https://img.shields.io/github/stars/vmindtech/vke-agent?style=for-the-badge
[stars-url]: https://github.com/vmindtech/vke-agent/stargazers
[issues-shield]: https://img.shields.io/github/issues/vmindtech/vke-agent?style=for-the-badge
[issues-url]: https://github.com/vmindtech/vke-agent/issues
[license-shield]: https://img.shields.io/github/license/vmindtech/vke-agent?style=for-the-badge
[license-url]: https://github.com/vmindtech/vke-agent/blob/main/LICENSE