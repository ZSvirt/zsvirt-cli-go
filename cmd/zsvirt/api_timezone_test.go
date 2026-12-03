package main

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	_ "time/tzdata"

	sdk "github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/client"
)

func TestAccessKeyTimeZone(t *testing.T) {
	requireManagementTransport(t)
	if _, ok := any(sdk.DefaultZSConfig("manager.example.test")).(interface {
		WithAccessKeyTimeZone(*time.Location) *sdk.ZSConfig
	}); !ok {
		if os.Getenv("ZSVIRT_REQUIRE_MANAGEMENT_CONTRACTS") == "1" {
			t.Fatal("the pinned SDK lacks access key time zone support")
		}
		t.Skip("the pinned SDK lacks access key time zone support")
	}
	dir := t.TempDir()
	configuration := filepath.Join(dir, "config.yaml")
	t.Setenv("ZSVIRT_CONFIG", configuration)
	t.Setenv("ZSVIRT_CA_FILE", "")
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	var requests, submissions, polls, utcReads, regionalReads, defaultReads atomic.Int32
	const secret = "synthetic-timezone-secret"
	const job = "/zstack/v1/api-jobs/synthetic-timezone"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		date := r.Header.Get("Date")
		auth := r.Header.Get("Authorization")
		key, _, _ := strings.Cut(strings.TrimPrefix(auth, "ZStack "), ":")
		mac := hmac.New(sha1.New, []byte(secret))
		fmt.Fprintf(mac, "%s\n%s\n%s", r.Method, date, strings.TrimPrefix(r.URL.EscapedPath(), "/zstack"))
		if auth != "ZStack "+key+":"+base64.StdEncoding.EncodeToString(mac.Sum(nil)) {
			t.Error("the received Date and path did not match the SDK HMAC")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		var parsed time.Time
		var parseErr error
		switch key {
		case "synthetic-utc":
			parsed, parseErr = time.Parse(http.TimeFormat, date)
			utcReads.Add(1)
		case "synthetic-berlin":
			parsed, parseErr = time.ParseInLocation(time.RFC1123, date, berlin)
			if parseErr == nil && date != parsed.In(berlin).Format(time.RFC1123) {
				parseErr = fmt.Errorf("Date does not represent the selected location")
			}
			regionalReads.Add(1)
		case "synthetic-default":
			defaultReads.Add(1)
		default:
			t.Error("unexpected access-key selector")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if key != "synthetic-default" && (parseErr != nil || time.Since(parsed).Abs() > time.Minute) {
			t.Errorf("invalid Date for the selected synthetic time zone: %v", parseErr)
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && (r.URL.Path == "/zstack/v1/zones" || r.URL.Path == "/zstack/v1/vm-instances"):
			fmt.Fprint(w, `{"inventories":[],"total":0}`)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/vm-instances/"+firstVM:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"state":"Stopped"}]}`, firstVM)
		case r.Method == http.MethodPut && r.URL.Path == "/zstack/v1/vm-instances/"+firstVM+"/actions":
			submissions.Add(1)
			w.Header().Set("Location", job)
			w.WriteHeader(http.StatusAccepted)
		case r.Method == http.MethodGet && r.URL.Path == job:
			polls.Add(1)
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"state":"Running"}}`, firstVM)
		default:
			t.Errorf("unexpected synthetic timezone API route %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	run := testCLI(t, dir)
	t.Setenv("ZSVIRT_API_TIMEZONE", "invalid/example-zone")
	run(secret, "--error-format", "json", "login", server.URL, "--ak", "synthetic-utc", "--access-key-secret-stdin").diagnostic(t, 2, "invalid_arguments")
	if requests.Load() != 0 {
		t.Fatal("an invalid time zone reached the API")
	}
	t.Setenv("ZSVIRT_API_TIMEZONE", "UTC")
	run(secret, "login", server.URL, "--context-name", "utc", "--ak", "synthetic-utc", "--access-key-secret-stdin").check(t, 0)
	run("", "--context", "utc", "get", "zones").check(t, 0)
	run("", "--context", "utc", "instance", "start", firstVM, "--uuid-only", "--yes").check(t, 0)
	t.Setenv("ZSVIRT_API_TIMEZONE", "Europe/Berlin")
	run(secret, "login", server.URL, "--context-name", "regional", "--ak", "synthetic-berlin", "--access-key-secret-stdin").check(t, 0)
	run("", "--context", "regional", "get", "zones").check(t, 0)
	config, err := os.ReadFile(configuration)
	if err != nil || strings.Contains(string(config), "Europe/Berlin") || strings.Contains(string(config), "UTC") {
		t.Fatal("CLI signing time zone should remain process-scoped")
	}
	t.Setenv("ZSVIRT_API_TIMEZONE", "invalid/example-zone")
	before := requests.Load()
	run("", "--context", "utc", "--error-format", "json", "get", "zones").diagnostic(t, 2, "invalid_arguments")
	if requests.Load() != before {
		t.Fatal("an invalid override on a saved context reached the API")
	}
	t.Run("PowerShell keeps separate connection signing zones", func(t *testing.T) {
		runPowerShellScript(t, dir, "RealApiTimeZone.ps1", "-Endpoint", server.URL)
		if submissions.Load() != 1 || polls.Load() != 1 || regionalReads.Load() != 4 || defaultReads.Load() != 2 || utcReads.Load() != 7 {
			t.Fatalf("unexpected signed reads: UTC=%d regional=%d default=%d submissions=%d polls=%d", utcReads.Load(), regionalReads.Load(), defaultReads.Load(), submissions.Load(), polls.Load())
		}
	})
}
