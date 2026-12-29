package management

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestNewAPITransportHTTPSPreservesInheritedTLSConfig(t *testing.T) {
	inherited := http.DefaultTransport.(*http.Transport).Clone().TLSClientConfig
	if inherited == nil {
		t.Fatal("default transport does not provide an inherited TLS configuration")
	}
	verifyConfig := func(t *testing.T, transport *http.Transport) *tls.Config {
		t.Helper()
		config := transport.TLSClientConfig
		if config == nil {
			t.Fatal("HTTPS transport has no explicit TLS configuration")
		}
		if config.MinVersion != tls.VersionTLS12 {
			t.Fatalf("minimum TLS version = %d, want TLS 1.2 (%d)", config.MinVersion, tls.VersionTLS12)
		}
		if !slices.Equal(config.NextProtos, inherited.NextProtos) {
			t.Fatalf("ALPN protocols = %q, want inherited %q", config.NextProtos, inherited.NextProtos)
		}
		if config.InsecureSkipVerify {
			t.Fatal("certificate verification was disabled")
		}
		return config
	}

	t.Run("system roots", func(t *testing.T) {
		t.Setenv("ZSVIRT_CA_FILE", "")
		transport, err := newAPITransport("https")
		if err != nil {
			t.Fatalf("newAPITransport() error = %v", err)
		}
		config := verifyConfig(t, transport)
		if config.RootCAs != inherited.RootCAs {
			t.Fatal("system-root configuration should preserve the inherited root selection")
		}
	})

	t.Run("custom CA bundle", func(t *testing.T) {
		server := httptest.NewTLSServer(http.NotFoundHandler())
		defer server.Close()

		bundle := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
		path := filepath.Join(t.TempDir(), "roots.pem")
		if err := os.WriteFile(path, bundle, 0o600); err != nil {
			t.Fatalf("write CA bundle: %v", err)
		}
		t.Setenv("ZSVIRT_CA_FILE", path)

		transport, err := newAPITransport("https")
		if err != nil {
			t.Fatalf("newAPITransport() error = %v", err)
		}
		config := verifyConfig(t, transport)
		if config.RootCAs == nil {
			t.Fatal("custom CA bundle did not configure a root pool")
		}
		if _, err := server.Certificate().Verify(x509.VerifyOptions{Roots: config.RootCAs}); err != nil {
			t.Fatalf("verify certificate with custom root pool: %v", err)
		}
	})
}

func TestNewAPITransportIgnoresCAFileForPlainHTTP(t *testing.T) {
	t.Setenv("ZSVIRT_CA_FILE", filepath.Join(t.TempDir(), "missing.pem"))

	transport, err := newAPITransport("http")
	if err != nil {
		t.Fatalf("newAPITransport() error = %v", err)
	}
	if transport == nil {
		t.Fatal("newAPITransport() returned no transport")
	}
}
