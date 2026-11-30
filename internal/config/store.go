package config

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"

	"github.com/gofrs/flock"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
	"gopkg.in/yaml.v3"
)

const (
	Account   = "account"
	AccessKey = "access-key"
)

type Context struct {
	Endpoint        string `yaml:"endpoint"`
	AuthType        string `yaml:"auth_type,omitempty"`
	Username        string `yaml:"username,omitempty"`
	Password        string `yaml:"password,omitempty"`
	AccessKeyID     string `yaml:"access_key_id,omitempty"`
	AccessKeySecret string `yaml:"access_key_secret,omitempty"`
	SessionUUID     string `yaml:"session_uuid,omitempty"`
}

type Config struct {
	Current  string             `yaml:"current-context"`
	Contexts map[string]Context `yaml:"contexts"`
}

type Store struct{ Path string }

func DefaultStore() (Store, error) {
	if path := os.Getenv("ZSVIRT_CONFIG"); path != "" {
		return Store{Path: path}, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return Store{}, output.Failure(output.General, "Cannot locate the configuration directory. Set ZSVIRT_CONFIG.")
	}
	return Store{Path: filepath.Join(home, ".zsvirt-cli", "config.yaml")}, nil
}

func (s Store) Load() (*Config, error) {
	cfg := &Config{Contexts: map[string]Context{}}
	info, err := os.Lstat(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, output.Failure(output.General, "Unable to read the configuration file.")
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return nil, output.Failure(output.General, "Configuration permissions must restrict access to the owner.")
	}
	data, err := os.ReadFile(s.Path)
	if err != nil {
		return nil, output.Failure(output.General, "Unable to read the configuration file.")
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, output.Failure(output.General, "Configuration contains invalid YAML.")
	}
	if cfg.Contexts == nil {
		cfg.Contexts = map[string]Context{}
	}
	return cfg, nil
}

func (s Store) Update(ctx context.Context, apply func(*Config) error) error {
	dir := filepath.Dir(s.Path)
	storageErr := output.Failure(output.General, "Unable to save the configuration file.")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return storageErr
	}
	lock := flock.New(s.Path+".lock", flock.SetPermissions(0600))
	ok, err := lock.TryLockContext(ctx, 25*time.Millisecond)
	if err != nil || !ok {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return output.Failure(output.Timeout, "Timed out waiting for the configuration lock.")
		}
		if ctx.Err() != nil {
			return output.Failure(output.Canceled, "Configuration update canceled.")
		}
		return storageErr
	}
	defer lock.Close()
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	if err = apply(cfg); err != nil {
		return err
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return storageErr
	}
	tmp, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return storageErr
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err = tmp.Write(data); err != nil {
		return storageErr
	}
	if err = tmp.Sync(); err != nil {
		return storageErr
	}
	if err = tmp.Close(); err != nil {
		return storageErr
	}
	if err = os.Rename(tmp.Name(), s.Path); err != nil {
		return storageErr
	}
	return nil
}

func (c *Config) Select(override string) (string, Context, error) {
	name := override
	if name == "" {
		name = c.Current
	}
	if name == "" {
		return "", Context{}, output.Failure(output.Auth, "No current context. Use login or config use-context.")
	}
	value, ok := c.Contexts[name]
	if !ok {
		return "", Context{}, output.Failure(output.NotFound, "The selected context does not exist.")
	}
	return name, value, nil
}

func ValidateName(name string) error {
	if name == "" || strings.TrimSpace(name) != name || strings.ContainsFunc(name, unicode.IsControl) {
		return output.Failure(output.Usage, "The context name must be nonempty and contain no control characters.")
	}
	return nil
}

func (c Context) Type() string {
	if c.AuthType != "" {
		return c.AuthType
	}
	if c.AccessKeyID != "" || c.AccessKeySecret != "" {
		return AccessKey
	}
	return Account
}

func (c Context) HasCredentials() bool {
	switch c.Type() {
	case Account:
		return c.SessionUUID != ""
	case AccessKey:
		return c.AccessKeyID != "" && c.AccessKeySecret != ""
	default:
		return false
	}
}
