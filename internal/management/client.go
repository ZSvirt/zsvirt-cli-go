package management

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode"

	sdk "github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/client"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/httputils"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/config"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type Endpoint struct {
	Scheme string
	Host   string
	Port   int
}

func ParseEndpoint(raw string) (Endpoint, error) {
	bad := output.Failure(output.Usage, "Expected an endpoint such as host[:port] or https://host[:port].")
	if raw == "" || strings.ContainsFunc(raw, unicode.IsSpace) || strings.ContainsFunc(raw, unicode.IsControl) {
		return Endpoint{}, bad
	}
	input := raw
	schemeless := !strings.Contains(raw, "://")
	if schemeless {
		input = "http://" + raw
	}
	u, err := url.Parse(input)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(raw, "#") ||
		(u.Path != "" && u.Path != "/" && u.Path != "/zstack" && u.Path != "/zstack/") ||
		(u.Scheme != "http" && u.Scheme != "https") || strings.HasSuffix(u.Host, ":") {
		return Endpoint{}, bad
	}
	host := u.Hostname()
	if strings.Contains(host, ":") && net.ParseIP(host) == nil {
		return Endpoint{}, bad
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(u.Host, "[") {
		return Endpoint{}, bad
	}
	port := 8080
	if !schemeless {
		port = 80
		if u.Scheme == "https" {
			port = 443
		}
	}
	if u.Port() != "" {
		port, err = strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 {
			return Endpoint{}, bad
		}
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return Endpoint{u.Scheme, host, port}, nil
}

func AccessKeyTimeZone() (*time.Location, error) {
	name := os.Getenv("ZSVIRT_API_TIMEZONE")
	if name == "" {
		return nil, nil
	}
	zone, err := time.LoadLocation(name)
	if err != nil {
		return nil, output.Failure(output.Usage, "Set ZSVIRT_API_TIMEZONE to a valid IANA time zone.")
	}
	return zone, nil
}

func newClient(endpoint Endpoint, accessKeyZone *time.Location, configure func(*sdk.ZSConfig)) (*sdk.ZSClient, error) {
	settings := sdk.NewZSConfig(endpoint.Host, endpoint.Port, "zstack")
	// Keep the offline CLI buildable against the reference tag during the SDK
	// rollout. Networking requires the upstream opt-in secure transport.
	secure, ok := any(settings).(interface {
		WithAPITransport(string, *http.Transport) *sdk.ZSConfig
	})
	if !ok {
		return nil, output.Failure(output.General, "This build lacks the SDK management transport required for network commands.")
	}
	if accessKeyZone != nil {
		zoned, ok := any(settings).(interface {
			WithAccessKeyTimeZone(*time.Location) *sdk.ZSConfig
		})
		if !ok {
			return nil, output.Failure(output.General, "This build lacks SDK access key time zone support.")
		}
		zoned.WithAccessKeyTimeZone(accessKeyZone)
	}
	transport, err := newAPITransport(endpoint.Scheme)
	if err != nil {
		return nil, err
	}
	secure.WithAPITransport(endpoint.Scheme, transport)
	configure(settings)
	return sdk.NewZSClient(settings), nil
}

func newAPITransport(scheme string) (*http.Transport, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if scheme != "https" {
		return transport, nil
	}

	config := transport.TLSClientConfig
	if config != nil {
		config = config.Clone()
	} else {
		config = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	config.MinVersion = tls.VersionTLS12

	if path := os.Getenv("ZSVIRT_CA_FILE"); path != "" {
		pem, err := os.ReadFile(path)
		if err != nil {
			return nil, output.Failure(output.Usage, "Unable to read the ZSVIRT_CA_FILE certificate bundle.")
		}
		roots, err := x509.SystemCertPool()
		if err != nil || !roots.AppendCertsFromPEM(pem) {
			return nil, output.Failure(output.Usage, "Unable to load the ZSVIRT_CA_FILE certificate bundle.")
		}
		config.RootCAs = roots
	}
	transport.TLSClientConfig = config
	return transport, nil
}

func Login(ctx context.Context, endpoint Endpoint, username, password string) (string, error) {
	client, err := newClient(endpoint, nil, func(settings *sdk.ZSConfig) { settings.LoginAccount(username, password) })
	if err != nil {
		return "", err
	}
	session, err := client.Login(ctx)
	if err != nil {
		return "", apiError(ctx, err)
	}
	if session == nil || !validSessionID(session.Uuid) {
		return "", output.Failure(output.API, "The login response contained no usable session.")
	}
	return session.Uuid, nil
}

func Revoke(ctx context.Context, endpoint Endpoint, entry config.Context) error {
	if !validSessionID(entry.SessionUUID) {
		return output.Failure(output.Auth, "The saved session is invalid.")
	}
	client, err := savedClient(endpoint, entry, false)
	if err != nil {
		return err
	}
	return apiError(ctx, client.Logout(ctx))
}

func savedClient(endpoint Endpoint, entry config.Context, readOnly bool) (*sdk.ZSClient, error) {
	var accessKeyZone *time.Location
	if entry.Type() == config.AccessKey {
		var err error
		accessKeyZone, err = AccessKeyTimeZone()
		if err != nil {
			return nil, err
		}
	}
	client, err := newClient(endpoint, accessKeyZone, func(settings *sdk.ZSConfig) {
		settings.ReadOnly(readOnly)
		if entry.Type() == config.AccessKey {
			settings.AccessKey(entry.AccessKeyID, entry.AccessKeySecret)
		} else {
			settings.LoginAccount(entry.Username, "")
		}
	})
	if err == nil && entry.Type() == config.Account {
		client.LoadSession(entry.SessionUUID)
	}
	return client, err
}

func Probe(ctx context.Context, endpoint Endpoint, entry config.Context, valid func()) error {
	if entry.Type() == config.Account && !validSessionID(entry.SessionUUID) {
		return output.Failure(output.Auth, "The saved session is invalid.")
	}
	client, err := savedClient(endpoint, entry, true)
	if err != nil {
		return err
	}
	if entry.Type() == config.Account {
		result, err := client.ValidateSessionId(ctx, entry.SessionUUID)
		if err != nil {
			return apiError(ctx, err)
		}
		if !result["valid"] {
			return output.Failure(output.Auth, "The saved session is invalid.")
		}
		valid()
	}
	query := param.NewQueryParam()
	query.Limit(1)
	var rows *jsonutils.JSONArray
	if err := client.List(ctx, "v1/zones", &query, &rows); err != nil {
		return apiError(ctx, err)
	}
	if rows == nil {
		return output.Failure(output.API, "The zone query response lacks inventories.")
	}
	return nil
}

func validSessionID(id string) bool {
	return len(id) > 0 && len(id) <= 256 && id != "." && id != ".." && !strings.ContainsFunc(id, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_')
	})
}

func apiError(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	switch ctx.Err() {
	case context.Canceled:
		return output.Failure(output.Canceled, "The API request was canceled.")
	case context.DeadlineExceeded:
		return output.Failure(output.Timeout, "The API request timed out.")
	}
	if classified := classifySDKError(err); classified != nil {
		return classified
	}
	var response *httputils.JSONClientError
	if errors.As(err, &response) {
		if deniedServiceCode(response.Data.Id) || deniedServiceCode(response.Class) {
			return output.Failure(output.Auth, "Authentication or permission check failed.")
		}
		switch response.Code {
		case 400, 422:
			return output.Failure(output.Usage, "The API rejected the request parameters.")
		case 401, 403:
			return output.Failure(output.Auth, "Authentication or permission check failed.")
		case 404:
			return output.Failure(output.NotFound, "The API resource was not found.")
		case 409:
			return output.Failure(output.Conflict, "The operation conflicts with current resource state.")
		case 408, 504:
			return output.Failure(output.Timeout, "The API request timed out.")
		case 499:
			return output.Failure(output.Connection, "Unable to communicate with the configured endpoint.")
		}
	}
	return output.Failure(output.API, "The API rejected the request or returned an invalid response.")
}

func deniedServiceCode(code string) bool {
	switch code {
	case "ID.1000", "ID.1002", "SYS.1018", "SYS.1019":
		return true
	default:
		return false
	}
}
