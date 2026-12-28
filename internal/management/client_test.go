package management

import (
	"crypto/tls"
	"crypto/x509"
	"testing"
)

func TestClientTLSConfigTrustsCustomRootsWithTLS12Minimum(t *testing.T) {
	roots := x509.NewCertPool()

	config := clientTLSConfig(roots)

	if config.RootCAs != roots {
		t.Fatal("custom root pool was not preserved")
	}
	if config.MinVersion != tls.VersionTLS12 {
		t.Fatalf("minimum TLS version = %d, want TLS 1.2 (%d)", config.MinVersion, tls.VersionTLS12)
	}
	if config.InsecureSkipVerify {
		t.Fatal("certificate verification was disabled")
	}
}
