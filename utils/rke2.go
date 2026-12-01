package utils

import (
	"errors"
	"fmt"
	"html/template"
	"os"
	"os/exec"
	"strings"

	"github.com/sirupsen/logrus"
	"github.com/vmindtech/vke-agent/models"
)

// rke2InstallScript downloads and runs the RKE2 installer. It is a fixed string: nothing from the node's
// user data is written into it. A variable so tests can run a harmless stand-in.
var rke2InstallScript = "curl -sfL https://get.rke2.io | sh -"

// ErrInvalidRKE2Version means the version from the node's user data is not shaped like a version.
var ErrInvalidRKE2Version = errors.New("the RKE2 version is not a valid version string")

const maxRKE2VersionLen = 64

// validRKE2Version reports whether v is shaped like a version tag ("v1.37.1+rke2r1"). It does not know
// which versions exist; the installer decides that. An empty version is allowed: the installer then
// picks its default.
func validRKE2Version(v string) bool {
	if len(v) > maxRKE2VersionLen {
		return false
	}
	for i, r := range v {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		case i > 0 && strings.ContainsRune(".+-_", r):
		default:
			return false
		}
	}
	return true
}

// rke2InstallCommand builds the command that runs the installer. The version and the node type reach
// the installer through its environment, where they are data. They used to be concatenated into the
// shell's command line, where a version such as "v1; some command" ran as root on the node.
func rke2InstallCommand(version, rke2AgentType string) *exec.Cmd {
	cmd := exec.Command("sh", "-c", rke2InstallScript)
	cmd.Env = append(os.Environ(), "INSTALL_RKE2_VERSION="+version, "INSTALL_RKE2_TYPE="+rke2AgentType)
	return cmd
}

func RKE2Install(version string, rke2AgentType string) error {
	logrus.Info("RKE2 Install...")
	if !validRKE2Version(version) {
		return ErrInvalidRKE2Version
	}
	installCommand := rke2InstallCommand(version, rke2AgentType)
	installCommand.Stdout = os.Stdout
	installCommand.Stderr = os.Stderr
	return installCommand.Run()
}

func RKE2ServiceEnable(rke2AgentType string) error {
	logrus.Info("RKE2 Enabled...")
	serviceName := "rke2-server"
	if rke2AgentType == "agent" {
		serviceName = "rke2-agent"
	}

	rke2ServiceEnableCommand := exec.Command("sudo", "systemctl", "enable", serviceName)
	rke2ServiceEnableCommand.Stdout = os.Stdout
	rke2ServiceEnableCommand.Stderr = os.Stderr
	return rke2ServiceEnableCommand.Run()
}

func RKE2ServiceStart(rke2AgentType string) error {
	logrus.Info("RKE2 started...")
	serviceName := "rke2-server"
	if rke2AgentType == "agent" {
		serviceName = "rke2-agent"
	}

	rke2ServiceStartCommand := exec.Command("sudo", "systemctl", "start", serviceName)
	rke2ServiceStartCommand.Stdout = os.Stdout
	rke2ServiceStartCommand.Stderr = os.Stderr
	return rke2ServiceStartCommand.Run()
}

func RKE2Config(initialize bool, serverAddress, rke2AgentType, rke2Token, TlsSan, rke2NodeLabel, rke2NodeTaints string) error {
	logrus.Info("RKE2 config creating...")

	hostname, err := os.Hostname()
	if err != nil {
		logrus.Error("Error getting hostname:", err)
		return err
	}

	fmt.Println(rke2NodeLabel)

	rke2NodeLabelsArr := strings.Split(rke2NodeLabel, ",")

	var rke2NodeTaintsArr []string
	if rke2NodeTaints != "" {
		rke2NodeTaintsArr = strings.Split(rke2NodeTaints, ",")
	}

	cluster := []models.InitMaster{
		{
			NodeName:       hostname,
			Token:          rke2Token,
			TlsSan:         TlsSan,
			Initialize:     initialize,
			ServerAddress:  serverAddress,
			Rke2AgentType:  rke2AgentType,
			Rke2NodeLabel:  rke2NodeLabelsArr,
			Rke2NodeTaints: rke2NodeTaintsArr,
		},
	}

	var yamlFile = "config.yaml"
	yaml, err := template.New(yamlFile).ParseFiles(yamlFile)
	if err != nil {
		logrus.Error("Error parsing YAML file:", err)
		return err
	}

	f, err := os.Create("/etc/rancher/rke2/config.yaml")
	if err != nil {
		logrus.Error("Error creating config.yaml file:", err)
		return err
	}
	defer f.Close()

	err = yaml.Execute(f, cluster)
	if err != nil {
		logrus.Error("Error executing YAML template:", err)
		return err
	}

	logrus.Info("RKE2 config created.")
	return nil
}
