package service

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestK8sRegistrySecret(t *testing.T) {
	manifest, err := K8sRegistrySecret("registry.example.com", "build-user", "token-value", "registry-creds", "apps", 2)
	if err != nil {
		t.Fatalf("K8sRegistrySecret() error = %v", err)
	}

	var secret struct {
		APIVersion string            `yaml:"apiVersion"`
		Kind       string            `yaml:"kind"`
		Metadata   map[string]string `yaml:"metadata"`
		Type       string            `yaml:"type"`
		Data       map[string]string `yaml:"data"`
	}
	if err := yaml.Unmarshal([]byte(manifest), &secret); err != nil {
		t.Fatalf("failed to decode generated manifest: %v", err)
	}
	if secret.APIVersion != "v1" || secret.Kind != "Secret" || secret.Type != "kubernetes.io/dockerconfigjson" {
		t.Fatalf("unexpected secret metadata: %#v", secret)
	}
	if secret.Metadata["name"] != "registry-creds" || secret.Metadata["namespace"] != "apps" {
		t.Fatalf("unexpected object metadata: %#v", secret.Metadata)
	}
	if !strings.Contains(manifest, "data:\n  .dockerconfigjson:") {
		t.Fatalf("expected two-space YAML indentation for data fields, got:\n%s", manifest)
	}

	configBytes, err := base64.StdEncoding.DecodeString(secret.Data[".dockerconfigjson"])
	if err != nil {
		t.Fatalf("failed to decode Docker config: %v", err)
	}
	var config struct {
		Auths map[string]struct {
			Username string `json:"username"`
			Password string `json:"password"`
			Auth     string `json:"auth"`
		} `json:"auths"`
	}
	if err := json.Unmarshal(configBytes, &config); err != nil {
		t.Fatalf("failed to parse Docker config JSON: %v", err)
	}
	credentials, ok := config.Auths["registry.example.com"]
	if !ok || credentials.Username != "build-user" || credentials.Password != "token-value" {
		t.Fatalf("unexpected registry credentials: %#v", credentials)
	}
	if decoded, err := base64.StdEncoding.DecodeString(credentials.Auth); err != nil || string(decoded) != "build-user:token-value" {
		t.Fatalf("unexpected auth field %q (decoded %q, err %v)", credentials.Auth, decoded, err)
	}
}

func TestK8sRegistrySecretOmitsEmptyNamespace(t *testing.T) {
	manifest, err := K8sRegistrySecret("registry.example.com", "user", "token", "pull-secret", "", 2)
	if err != nil {
		t.Fatalf("K8sRegistrySecret() error = %v", err)
	}
	if strings.Contains(manifest, "namespace:") {
		t.Fatalf("manifest should omit an empty namespace: %s", manifest)
	}
}

func TestK8sRegistrySecretCustomIndentation(t *testing.T) {
	manifest, err := K8sRegistrySecret("registry.example.com", "user", "token", "registry-creds", "apps", 9)
	if err != nil {
		t.Fatalf("K8sRegistrySecret() error = %v", err)
	}
	if !strings.Contains(manifest, "data:\n         .dockerconfigjson:") {
		t.Fatalf("expected nine-space YAML indentation for data fields, got:\n%s", manifest)
	}
}

func TestK8sRegistrySecretRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name, registry, username, token, secretName, namespace string
		indentation                                            int
	}{
		{name: "empty registry", username: "user", token: "token", secretName: "secret", indentation: 2},
		{name: "registry URL", registry: "https://registry.example.com", username: "user", token: "token", secretName: "secret", indentation: 2},
		{name: "empty username", registry: "registry.example.com", token: "token", secretName: "secret", indentation: 2},
		{name: "empty token", registry: "registry.example.com", username: "user", secretName: "secret", indentation: 2},
		{name: "invalid secret name", registry: "registry.example.com", username: "user", token: "token", secretName: "Bad_Name", indentation: 2},
		{name: "invalid namespace", registry: "registry.example.com", username: "user", token: "token", secretName: "secret", namespace: "Bad_Namespace", indentation: 2},
		{name: "indentation too small", registry: "registry.example.com", username: "user", token: "token", secretName: "secret", indentation: 1},
		{name: "indentation too large", registry: "registry.example.com", username: "user", token: "token", secretName: "secret", indentation: 10},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := K8sRegistrySecret(test.registry, test.username, test.token, test.secretName, test.namespace, test.indentation); err == nil {
				t.Fatal("expected invalid input error")
			}
		})
	}
}
