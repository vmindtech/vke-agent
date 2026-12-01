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
3. Use the vke-agent command to create Kubernetes nodes. Every node, the first master included, runs the same command:
   ```bash
    ./vke-agent --vkeAPIEndpoint={{.vkeAPIEndpoint}} --bootstrapToken={{.bootstrapToken}}
    ```

### Bootstrap token

The agent has two flags and takes nothing else on its command line. A node's command line comes from its user data, which Nova keeps for as long as the instance exists and serves from the metadata service to anything on the node that asks. So the command line says where VKE is and carries a single-use token. It does not say which cluster the node belongs to or what the node is, and there is no flag for the RKE2 token, a Keystone token or the application credential.

- Before anything else, the agent calls `POST <vkeAPIEndpoint>/node/bootstrap` with the token in the `X-Bootstrap-Token` header. The request names no cluster; VKE knows which one the token was issued for. Its body is an empty JSON object, because a firewall in front of VKE may refuse a POST that has no body.
- The answer is everything the node is set up with: the RKE2 token, whether the node is an RKE2 server or agent, the cluster API address, the Kubernetes version, and the node's labels and taints. The first master also receives the cluster's name and IDs, the application credential, the cloud auth URL and the versions of the components it installs. A joining node is not told which cluster it is in.
- The token works once. If VKE refuses it, the agent stops; if VKE cannot be reached or answers with a server error, the agent retries for about five minutes. An answer the node cannot be set up with stops the agent before it installs anything.
- The first master gets its own Keystone token from the application credential (`<cloudAuthUrl>/auth/tokens`) to push the kubeconfig.
- `--vkeAPIEndpoint` has to be an `https` URL, and so does the cloud auth URL the first master is given. The agent stops before it sends anything if one of them is not. No setting allows plain `http`, in test environments either.

VKE writes this command line for every node it creates. A VKE build that still passes the removed flags (`--rke2ClusterUUID`, `--serverAddress` and the rest) needs a vke-agent release from before this change, and this release needs a VKE build that answers `POST /node/bootstrap`.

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