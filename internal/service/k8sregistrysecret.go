package service

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

const maxK8sRegistrySecretIndentationSpaces = 9

// K8sRegistrySecret generates a Kubernetes image pull Secret for a container registry.
func K8sRegistrySecret(registry, username, accessToken, name, namespace string, indentation int) (string, error) {
	registry = strings.TrimSpace(registry)
	username = strings.TrimSpace(username)
	name = strings.TrimSpace(name)
	namespace = strings.TrimSpace(namespace)
	if registry == "" {
		return "", errors.New("registry server is required")
	}
	if strings.Contains(registry, "://") || strings.ContainsAny(registry, " \t\r\n") {
		return "", errors.New("registry server must be a hostname, optionally with a port or repository path")
	}
	if username == "" {
		return "", errors.New("username is required")
	}
	if accessToken == "" {
		return "", errors.New("access token is required")
	}
	if !validK8sDNSSubdomain(name) {
		return "", errors.New("secret name must be a valid Kubernetes DNS subdomain")
	}
	if namespace != "" && !validK8sDNSLabel(namespace) {
		return "", errors.New("namespace must be a valid Kubernetes DNS label")
	}
	if indentation < 2 || indentation > maxK8sRegistrySecretIndentationSpaces {
		return "", errors.New("indentation must be between 2 and 9 spaces")
	}

	type registryAuth struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Auth     string `json:"auth"`
	}
	dockerConfig, err := json.Marshal(struct {
		Auths map[string]registryAuth `json:"auths"`
	}{
		Auths: map[string]registryAuth{
			registry: {
				Username: username,
				Password: accessToken,
				Auth:     base64.StdEncoding.EncodeToString([]byte(username + ":" + accessToken)),
			},
		},
	})
	if err != nil {
		return "", fmt.Errorf("failed to encode Docker credentials: %w", err)
	}

	secret := struct {
		APIVersion string            `yaml:"apiVersion"`
		Kind       string            `yaml:"kind"`
		Metadata   map[string]string `yaml:"metadata"`
		Type       string            `yaml:"type"`
		Data       map[string]string `yaml:"data"`
	}{
		APIVersion: "v1",
		Kind:       "Secret",
		Metadata:   map[string]string{"name": name},
		Type:       "kubernetes.io/dockerconfigjson",
		Data:       map[string]string{".dockerconfigjson": base64.StdEncoding.EncodeToString(dockerConfig)},
	}
	if namespace != "" {
		secret.Metadata["namespace"] = namespace
	}

	var manifest bytes.Buffer
	encoder := yaml.NewEncoder(&manifest)
	encoder.SetIndent(indentation)
	err = encoder.Encode(secret)
	closeErr := encoder.Close()
	if err != nil {
		return "", fmt.Errorf("failed to encode Kubernetes Secret: %w", err)
	}
	if closeErr != nil {
		return "", fmt.Errorf("failed to finish encoding Kubernetes Secret: %w", closeErr)
	}
	return manifest.String(), nil
}

func validK8sDNSSubdomain(value string) bool {
	if len(value) == 0 || len(value) > 253 {
		return false
	}
	for _, label := range strings.Split(value, ".") {
		if !validK8sDNSLabel(label) {
			return false
		}
	}
	return true
}

func validK8sDNSLabel(value string) bool {
	if len(value) == 0 || len(value) > 63 || value[0] == '-' || value[len(value)-1] == '-' {
		return false
	}
	for _, char := range value {
		if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '-' {
			return false
		}
	}
	return true
}
