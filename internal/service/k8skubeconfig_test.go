package service

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func TestK8sKubeconfig_GeneratesConfig(t *testing.T) {
	result, err := K8sKubeconfig(" https://kubernetes.example.com:6443 ", " token-value ", "", "apps", "prod", "deployer", "deploy-prod")
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		APIVersion     string `yaml:"apiVersion"`
		Kind           string `yaml:"kind"`
		CurrentContext string `yaml:"current-context"`
		Clusters       []struct {
			Name    string `yaml:"name"`
			Cluster struct {
				Server string `yaml:"server"`
			} `yaml:"cluster"`
		} `yaml:"clusters"`
		Users []struct {
			Name string `yaml:"name"`
			User struct {
				Token string `yaml:"token"`
			} `yaml:"user"`
		} `yaml:"users"`
		Contexts []struct {
			Name    string `yaml:"name"`
			Context struct {
				Cluster   string `yaml:"cluster"`
				User      string `yaml:"user"`
				Namespace string `yaml:"namespace"`
			} `yaml:"context"`
		} `yaml:"contexts"`
	}
	if err := yaml.Unmarshal([]byte(result), &config); err != nil {
		t.Fatalf("invalid YAML: %v", err)
	}
	if config.APIVersion != "v1" || config.Kind != "Config" || config.CurrentContext != "deploy-prod" {
		t.Fatalf("unexpected config header/current context: %#v", config)
	}
	if len(config.Clusters) != 1 || config.Clusters[0].Name != "prod" || config.Clusters[0].Cluster.Server != "https://kubernetes.example.com:6443" {
		t.Fatalf("unexpected clusters: %#v", config.Clusters)
	}
	if len(config.Users) != 1 || config.Users[0].Name != "deployer" || config.Users[0].User.Token != "token-value" {
		t.Fatalf("unexpected users: %#v", config.Users)
	}
	if len(config.Contexts) != 1 || config.Contexts[0].Name != "deploy-prod" || config.Contexts[0].Context.Namespace != "apps" {
		t.Fatalf("unexpected contexts: %#v", config.Contexts)
	}
}

func TestK8sKubeconfig_EmbedsValidatedCA(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true,
		BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}, &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true,
		BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate}))
	result, err := K8sKubeconfig("https://kubernetes.example.com", "token", ca, "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Clusters []struct {
			Cluster struct {
				CA string `yaml:"certificate-authority-data"`
			} `yaml:"cluster"`
		} `yaml:"clusters"`
	}
	if err := yaml.Unmarshal([]byte(result), &config); err != nil {
		t.Fatal(err)
	}
	if len(config.Clusters) != 1 || config.Clusters[0].Cluster.CA != base64.StdEncoding.EncodeToString([]byte(strings.TrimSpace(ca))) {
		t.Fatalf("CA data does not contain the supplied certificate: %#v", config.Clusters)
	}
}

func TestK8sKubeconfig_DefaultNamesAndNoCA(t *testing.T) {
	result, err := K8sKubeconfig("https://kubernetes.example.com", "token", "", "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"name: kubernetes", "name: service-account", "current-context: service-account@kubernetes", "server: https://kubernetes.example.com", "token: token"} {
		if !strings.Contains(result, expected) {
			t.Errorf("result missing %q:\n%s", expected, result)
		}
	}
	if strings.Contains(result, "certificate-authority-data") {
		t.Errorf("unexpected CA data:\n%s", result)
	}
}

func TestK8sKubeconfig_RejectsInvalidInputs(t *testing.T) {
	tests := []struct{ name, server, token, ca, namespace string }{
		{name: "http server", server: "http://kubernetes.example.com", token: "token"},
		{name: "missing server", server: "", token: "token"},
		{name: "missing token", server: "https://kubernetes.example.com"},
		{name: "token whitespace", server: "https://kubernetes.example.com", token: "two words"},
		{name: "invalid CA", server: "https://kubernetes.example.com", token: "token", ca: "not a certificate"},
		{name: "invalid namespace", server: "https://kubernetes.example.com", token: "token", namespace: "Bad_Namespace"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := K8sKubeconfig(tt.server, tt.token, tt.ca, tt.namespace, "", "", ""); err == nil {
				t.Fatal("expected invalid input error")
			}
		})
	}
}
