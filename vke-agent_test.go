package main

import "testing"

// A flag's value comes from the node's user data, which Nova keeps and serves from the metadata service
// for the life of the instance. Join secrets therefore have no flag at all; the bootstrap token is the
// only way to get them.
func TestJoinSecretsHaveNoFlag(t *testing.T) {
	for _, name := range []string{"rke2Token", "rke2AgentVKEAPIAuthToken", "applicationCredentialID", "applicationCredentialKey"} {
		if rootCmd.PersistentFlags().Lookup(name) != nil {
			t.Errorf("--%s must not exist", name)
		}
	}
	if rootCmd.PersistentFlags().Lookup("bootstrapToken") == nil {
		t.Error("--bootstrapToken must exist")
	}
}
