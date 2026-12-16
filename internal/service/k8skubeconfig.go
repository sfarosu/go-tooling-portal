package service

import (
	"bytes"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"gopkg.in/yaml.v3"
)

// K8sKubeconfig generates a kubeconfig using an existing Kubernetes bearer token.
// It does not contact a cluster or issue tokens.
func K8sKubeconfig(server, token, caCertificate, namespace, clusterName, userName, contextName string) (string, error) {
	server = strings.TrimSpace(server)
	token = strings.TrimSpace(token)
	namespace = strings.TrimSpace(namespace)
	clusterName = strings.TrimSpace(clusterName)
	userName = strings.TrimSpace(userName)
	contextName = strings.TrimSpace(contextName)

	parsedServer, err := url.Parse(server)
	if err != nil || parsedServer.Scheme != "https" || parsedServer.Hostname() == "" || parsedServer.User != nil || parsedServer.RawQuery != "" || parsedServer.Fragment != "" {
		return "", errors.New("API server must be an https URL without credentials, query, or fragment")
	}
	if token == "" {
		return "", errors.New("service account token is required")
	}
	if strings.IndexFunc(token, func(r rune) bool { return r == ' ' || r == '\t' || r == '\r' || r == '\n' }) >= 0 {
		return "", errors.New("service account token must not contain whitespace")
	}
	if namespace != "" && !validK8sDNSLabel(namespace) {
		return "", errors.New("namespace must be a valid Kubernetes DNS label")
	}
	if clusterName == "" {
		clusterName = "kubernetes"
	}
	if userName == "" {
		userName = "service-account"
	}
	if contextName == "" {
		contextName = userName + "@" + clusterName
	}

	var caData string
	if strings.TrimSpace(caCertificate) != "" {
		caBytes := []byte(strings.TrimSpace(caCertificate))
		remaining := caBytes
		certificates := 0
		for len(remaining) > 0 {
			block, rest := pem.Decode(remaining)
			if block == nil {
				return "", errors.New("CA certificate must contain valid PEM-encoded certificates")
			}
			remaining = bytes.TrimSpace(rest)
			if block.Type != "CERTIFICATE" || len(block.Headers) != 0 {
				return "", errors.New("CA certificate must contain valid PEM-encoded certificates")
			}
			if _, err := x509.ParseCertificate(block.Bytes); err != nil {
				return "", errors.New("CA certificate must contain valid PEM-encoded certificates")
			}
			certificates++
		}
		if certificates == 0 {
			return "", errors.New("CA certificate must contain valid PEM-encoded certificates")
		}
		caData = base64.StdEncoding.EncodeToString(caBytes)
	}

	type cluster struct {
		Server                   string `yaml:"server"`
		CertificateAuthorityData string `yaml:"certificate-authority-data,omitempty"`
	}
	type namedCluster struct {
		Cluster cluster `yaml:"cluster"`
		Name    string  `yaml:"name"`
	}
	type user struct {
		Token string `yaml:"token"`
	}
	type namedUser struct {
		User user   `yaml:"user"`
		Name string `yaml:"name"`
	}
	type context struct {
		Cluster   string `yaml:"cluster"`
		User      string `yaml:"user"`
		Namespace string `yaml:"namespace,omitempty"`
	}
	type namedContext struct {
		Context context `yaml:"context"`
		Name    string  `yaml:"name"`
	}
	config := struct {
		APIVersion     string         `yaml:"apiVersion"`
		Kind           string         `yaml:"kind"`
		Clusters       []namedCluster `yaml:"clusters"`
		Contexts       []namedContext `yaml:"contexts"`
		CurrentContext string         `yaml:"current-context"`
		Users          []namedUser    `yaml:"users"`
	}{
		APIVersion: "v1",
		Kind:       "Config",
		Clusters: []namedCluster{{Name: clusterName, Cluster: cluster{
			Server:                   server,
			CertificateAuthorityData: caData,
		}}},
		Contexts: []namedContext{{Name: contextName, Context: context{
			Cluster: clusterName, User: userName, Namespace: namespace,
		}}},
		CurrentContext: contextName,
		Users:          []namedUser{{Name: userName, User: user{Token: token}}},
	}

	var output bytes.Buffer
	encoder := yaml.NewEncoder(&output)
	encoder.SetIndent(2)
	if err := encoder.Encode(config); err != nil {
		return "", fmt.Errorf("failed to encode kubeconfig: %w", err)
	}
	if err := encoder.Close(); err != nil {
		return "", fmt.Errorf("failed to finish encoding kubeconfig: %w", err)
	}
	return output.String(), nil
}
