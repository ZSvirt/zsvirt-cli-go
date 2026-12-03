package command

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/config"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
	"golang.org/x/term"
)

const authTimeout = 30 * time.Second

func (o *options) loginCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "login [endpoint]", Short: "Log in or save credentials for a context", Args: cobra.MaximumNArgs(1), RunE: o.login}
	flags := cmd.Flags()
	flags.String("context-name", "", "Name for the saved context (default: endpoint)")
	flags.Bool("no-switch", false, "Save credentials without changing the default context")
	flags.StringP("username", "u", "", "Account name")
	flags.StringP("password", "p", "", "Account password")
	flags.Bool("password-stdin", false, "Read a UTF-8 password from stdin until EOF without saving it")
	flags.Bool("save-password", true, "Save the password in the private configuration file")
	flags.String("access-key-id", "", "Access key ID for request signing")
	flags.String("access-key-secret", "", "Access key secret for request signing")
	flags.Bool("access-key-secret-stdin", false, "Read a UTF-8 access key secret from stdin until EOF")
	flags.String("ak", "", "Alias for --access-key-id")
	flags.String("sk", "", "Alias for --access-key-secret")
	return cmd
}

func (o *options) login(cmd *cobra.Command, args []string) error {
	if cmd.Flags().Changed("context") {
		return output.Failure(output.Usage, "Use --context-name with login.")
	}
	current, err := o.store.Load()
	if err != nil {
		return err
	}
	var address string
	if len(args) > 0 {
		address = args[0]
	} else {
		address = current.Contexts[current.Current].Endpoint
	}
	endpoint, err := management.ParseEndpoint(address)
	if err != nil {
		return err
	}

	flags := cmd.Flags()
	name, _ := flags.GetString("context-name")
	if name == "" {
		name = address
	}
	if err := config.ValidateName(name); err != nil {
		return err
	}
	expected, found := current.Contexts[name]
	entry, err := loginCredentials(cmd, address)
	if err != nil {
		return err
	}
	if entry.Type() == config.AccessKey {
		if _, err := management.AccessKeyTimeZone(); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), authTimeout)
	defer cancel()
	if entry.Type() == config.Account {
		entry.SessionUUID, err = management.Login(ctx, endpoint, entry.Username, entry.Password)
		if err != nil {
			return err
		}
		save, _ := flags.GetBool("save-password")
		stdin, _ := flags.GetBool("password-stdin")
		if !save || stdin {
			entry.Password = ""
		}
	}
	noSwitch, _ := flags.GetBool("no-switch")
	err = o.store.Update(ctx, func(latest *config.Config) error {
		if existing, exists := latest.Contexts[name]; exists != found || existing != expected {
			return output.Failure(output.Conflict, "The context changed during login. Its newer settings were kept.")
		}
		latest.Contexts[name] = entry
		if !noSwitch {
			latest.Current = name
		}
		return nil
	})
	if err != nil {
		return err
	}
	return o.print(cmd, map[string]string{"context": name, "authType": entry.Type(), "endpoint": entry.Endpoint}, func(w io.Writer) error {
		if entry.Type() == config.AccessKey {
			_, err := fmt.Fprintf(w, "Saved access key authentication for ZSVirt API server: %s\n", entry.Endpoint)
			return err
		}
		_, err := fmt.Fprintln(w, "Login successful. Session saved.")
		return err
	})
}

func loginCredentials(cmd *cobra.Command, address string) (config.Context, error) {
	flags := cmd.Flags()
	user, _ := flags.GetString("username")
	password, _ := flags.GetString("password")
	id, _ := flags.GetString("access-key-id")
	secret, _ := flags.GetString("access-key-secret")
	ak, _ := flags.GetString("ak")
	sk, _ := flags.GetString("sk")
	passwordStdin, _ := flags.GetBool("password-stdin")
	keyStdin, _ := flags.GetBool("access-key-secret-stdin")
	save, _ := flags.GetBool("save-password")
	invalid := output.Failure(output.Usage, "Specify either account credentials or an access-key pair. Check the stdin options in login --help.")
	if (id != "" && ak != "" && id != ak) || (secret != "" && sk != "" && secret != sk) {
		return config.Context{}, invalid
	}
	if id == "" {
		id = ak
	}
	if secret == "" {
		secret = sk
	}
	if passwordStdin && (flags.Changed("password") || user == "" || (save && flags.Changed("save-password"))) {
		return config.Context{}, invalid
	}
	if keyStdin && (id == "" || flags.Changed("access-key-secret") || flags.Changed("sk")) {
		return config.Context{}, invalid
	}
	if id == "" && secret == "" && user == "" && password == "" && !passwordStdin && !keyStdin {
		id, secret = os.Getenv("ZSVIRT_ACCESS_KEY_ID"), os.Getenv("ZSVIRT_ACCESS_KEY_SECRET")
	}
	if id != "" || secret != "" || keyStdin {
		if id == "" || user != "" || password != "" || passwordStdin {
			return config.Context{}, invalid
		}
		if keyStdin {
			var err error
			secret, err = readSecret(cmd.InOrStdin())
			if err != nil {
				return config.Context{}, err
			}
		}
		if secret == "" {
			return config.Context{}, invalid
		}
		return config.Context{Endpoint: address, AuthType: config.AccessKey, AccessKeyID: id, AccessKeySecret: secret}, nil
	}
	if passwordStdin {
		var err error
		password, err = readSecret(cmd.InOrStdin())
		if err != nil {
			return config.Context{}, err
		}
	} else if user == "" || password == "" {
		file, ok := cmd.InOrStdin().(*os.File)
		errorFormat, _ := flags.GetString("error-format")
		if !ok || errorFormat == "json" || !term.IsTerminal(int(file.Fd())) {
			return config.Context{}, invalid
		}
		if user == "" {
			_, _ = fmt.Fprint(cmd.ErrOrStderr(), "Username: ")
			value, err := bufio.NewReader(file).ReadString('\n')
			if err != nil {
				return config.Context{}, invalid
			}
			user = strings.TrimSpace(value)
		}
		if password == "" {
			_, _ = fmt.Fprint(cmd.ErrOrStderr(), "Password: ")
			value, err := term.ReadPassword(int(file.Fd()))
			_, _ = fmt.Fprintln(cmd.ErrOrStderr())
			if err != nil {
				return config.Context{}, invalid
			}
			password = string(value)
			clear(value)
		}
	}
	if user == "" || password == "" {
		return config.Context{}, invalid
	}
	return config.Context{Endpoint: address, AuthType: config.Account, Username: user, Password: password}, nil
}

func readSecret(input io.Reader) (string, error) {
	const limit = 64 * 1024
	value, err := io.ReadAll(io.LimitReader(input, limit+1))
	defer clear(value)
	if err != nil || len(value) == 0 || len(value) > limit || !utf8.Valid(value) {
		return "", output.Failure(output.Usage, "Expected 1 to 65536 bytes of UTF-8 credentials on stdin.")
	}
	return string(value), nil
}

func (o *options) logoutCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "logout", Short: "Revoke the saved session and clear selected credentials", Args: cobra.NoArgs, RunE: o.logout}
	cmd.Flags().Bool("local", false, "Clear local credentials without making a remote request")
	cmd.Flags().Duration("request-timeout", authTimeout, "Deadline for revocation and configuration update")
	return cmd
}

func (o *options) logout(cmd *cobra.Command, _ []string) error {
	name, entry, err := o.selected()
	if err != nil {
		return err
	}
	timeout, _ := cmd.Flags().GetDuration("request-timeout")
	if timeout <= 0 {
		return output.Failure(output.Usage, "Expected a positive --request-timeout.")
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
	defer cancel()
	local, _ := cmd.Flags().GetBool("local")
	if !local && entry.Type() == config.Account && entry.SessionUUID != "" {
		endpoint, err := management.ParseEndpoint(entry.Endpoint)
		if err != nil {
			return err
		}
		if err = management.Revoke(ctx, endpoint, entry); err != nil {
			return err
		}
	}
	err = o.store.Update(ctx, func(cfg *config.Config) error {
		if current, ok := cfg.Contexts[name]; !ok || current != entry {
			return output.Failure(output.Conflict, "The context changed during logout. Its newer settings were kept.")
		}
		cfg.Contexts[name] = config.Context{Endpoint: entry.Endpoint, AuthType: entry.Type(), Username: entry.Username}
		return nil
	})
	if err != nil {
		return err
	}
	return o.print(cmd, map[string]string{"context": name, "action": "logout"}, func(w io.Writer) error {
		_, err := fmt.Fprintln(w, "Logged out. Selected context credentials cleared.")
		return err
	})
}
