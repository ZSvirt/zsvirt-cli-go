// Package sandbox binds the tenant SDK to the Sandbox command tree.
package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
	sdk "github.com/terraform-zstack-modules/zsvirt-sdk-go/pkg/client"
)

type call func(*cobra.Command, *sdk.SandboxClient, []string) error

type settings struct {
	endpoint string
	key      string
	timeout  time.Duration
}

var requestKey = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

func New() *cobra.Command {
	top := &cobra.Command{Use: "sandbox", Short: "Create, inspect and operate tenant sandboxes"}
	top.Args = cobra.NoArgs
	top.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }
	var s settings
	flags := top.PersistentFlags()
	flags.StringVar(&s.endpoint, "endpoint", "", "Tenant API origin (defaults to ZSVIRT_SANDBOX_ENDPOINT)")
	flags.StringVar(&s.key, "request-key", "", "Stable idempotency key for the write intent")
	flags.DurationVar(&s.timeout, "timeout", 2*time.Minute, "Maximum time for the command, including waits")
	s.addLifecycle(top)
	s.addWorkspace(top)
	s.addExecution(top)
	return top
}

func (s *settings) add(top *cobra.Command, use, short string, args cobra.PositionalArgs, write bool, run call) *cobra.Command {
	cmd := &cobra.Command{Use: use, Short: short, Args: args}
	var yes, preview bool
	if write {
		cmd.Flags().BoolVar(&yes, "yes", false, "Confirm the specified tenant write")
		cmd.Flags().BoolVar(&preview, "dry-run", false, "Preview locally without credentials, stdin or a request")
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if cmd.Flags().Changed("context") {
			return output.Failure(output.Usage, "Sandbox commands use the tenant endpoint and token. Remove --context.")
		}
		if s.timeout <= 0 {
			return output.Failure(output.Usage, "Specify a positive --timeout.")
		}
		if write && !requestKey.MatchString(s.key) {
			return output.Failure(output.Usage, "Specify a request key of up to 128 letters, digits, dots, underscores or hyphens.")
		}
		if preview {
			plan := map[string]any{"dryRun": true, "action": cmd.Name()}
			if cmd.Name() == "create" {
				plan["templateVersion"] = args[0]
			} else {
				plan["sandboxId"] = args[0]
			}
			if cmd.Name() == "cancel" {
				plan["executionId"] = args[1]
			}
			if cmd.Name() == "write" {
				plan["name"] = args[1]
			}
			return show(cmd, plan)
		}
		if write && !yes {
			return output.Failure(output.Usage, "Pass --yes to confirm this tenant write.")
		}
		c, err := s.client()
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), s.timeout)
		defer cancel()
		cmd.SetContext(ctx)
		return diagnose(run(cmd, c, args), cmd.Name())
	}
	top.AddCommand(cmd)
	return cmd
}

func (s *settings) client() (*sdk.SandboxClient, error) {
	endpoint := s.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("ZSVIRT_SANDBOX_ENDPOINT")
	}
	token := os.Getenv("ZSVIRT_SANDBOX_TOKEN")
	if token == "" {
		return nil, output.Failure(output.Auth, "Set ZSVIRT_SANDBOX_TOKEN for the authorized tenant.")
	}
	c, err := sdk.NewSandboxClient(endpoint, func(context.Context) (string, error) { return token, nil }, nil)
	if err != nil {
		return nil, output.Failure(output.Usage, "Set --endpoint or ZSVIRT_SANDBOX_ENDPOINT to an HTTPS tenant origin or a loopback test endpoint.")
	}
	return c, nil
}

func show(cmd *cobra.Command, value any) error {
	format, _ := cmd.Flags().GetString("output")
	if !cmd.Flags().Changed("output") {
		format = "json"
	}
	if format == "json" {
		if err := json.NewEncoder(cmd.OutOrStdout()).Encode(value); err != nil {
			return output.Failure(output.Write, "Unable to write Sandbox JSON.")
		}
		return nil
	}
	return output.Print(cmd.OutOrStdout(), format, value, func(w io.Writer) error {
		if format == "table" {
			table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
			switch row := value.(type) {
			case []sdk.SandboxDescription:
				fmt.Fprintln(table, "SANDBOX\tTEMPLATE\tSTATE")
				for _, item := range row {
					fmt.Fprintf(table, "%s\t%s\t%s\n", item.SandboxID, item.TemplateVersion, item.State)
				}
				return table.Flush()
			case sdk.SandboxDescription:
				fmt.Fprintln(table, "SANDBOX\tTEMPLATE\tSTATE")
				fmt.Fprintf(table, "%s\t%s\t%s\n", row.SandboxID, row.TemplateVersion, row.State)
				return table.Flush()
			}
		}
		switch row := value.(type) {
		case sdk.SandboxExecution:
			status := row.State
			switch row.State {
			case "Exited", "Cancelled", "TimedOut":
				status = fmt.Sprintf("%s (exit %d)", status, row.ExitCode)
			}
			if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "%s %s\n%s", row.ExecutionID, status, row.Stderr); err != nil {
				return err
			}
			_, err := io.WriteString(w, row.Stdout)
			return err
		case sdk.SandboxReceipt:
			_, err := fmt.Fprintf(w, "%s %s\n", row.SandboxID, row.OperationID)
			return err
		case sdk.SandboxDescription:
			_, err := fmt.Fprintf(w, "%s %s %s\n", row.SandboxID, row.TemplateVersion, row.State)
			return err
		default:
			return json.NewEncoder(w).Encode(value)
		}
	})
}

func result[T any](cmd *cobra.Command, value T, err error) error {
	if err != nil {
		return err
	}
	return show(cmd, value)
}

func diagnose(err error, action string) error {
	if err == nil {
		return nil
	}
	var typed *output.Error
	if errors.As(err, &typed) {
		return typed
	}
	switch {
	case errors.Is(err, context.Canceled):
		return output.Failure(output.Canceled, "Sandbox request interrupted. Check the known resource or execution before repeating a write.")
	case errors.Is(err, context.DeadlineExceeded):
		return output.Failure(output.Timeout, "Sandbox request timed out. Check the known resource or execution before repeating a write.")
	}
	var problem *sdk.SandboxError
	if errors.As(err, &problem) {
		message, code := "Sandbox tenant API rejected the request.", output.API
		switch problem.Status {
		case 400, 422:
			message, code = "Sandbox tenant API rejected the request arguments.", output.Usage
		case 401, 403:
			message, code = "Sandbox tenant credentials are invalid or lack permission.", output.Auth
		case 404, 410:
			message, code = "Sandbox resource is not visible or no longer available.", output.NotFound
		case 409:
			message, code = "Sandbox tenant request conflicted with current state.", output.Conflict
		case 429, 502, 503, 504:
			message, code = "Sandbox tenant API or guest is temporarily unavailable.", output.Connection
		}
		e := &output.Error{Code: code, Message: message, Phase: action}
		switch problem.Code {
		case "CURSOR_GAP":
			e.Reason = problem.Code
			e.Message = "The event cursor is no longer available. Query the same execution for its retained result."
		case "OUTCOME_UNKNOWN":
			e.Reason = problem.Code
			e.Message = "The Sandbox operation outcome is unknown. Query the original execution before taking another action."
		case "INVALID_KEY", "FORBIDDEN", "EXPIRED", "BUSY", "GUEST_UNAVAILABLE", "CONFLICT":
			e.Reason = problem.Code
		}
		if safeSegment(problem.ExecutionID) {
			e.ExecutionID = problem.ExecutionID
		}
		return e
	}
	if action == "events" {
		return &output.Error{Code: output.Connection, Phase: "events", Message: "Execution event stream interrupted. Resume from the last processed cursor."}
	}
	return output.Failure(output.Connection, "Sandbox operation could not be completed. Check the tenant connection and known resource state.")
}

func safeSegment(value string) bool {
	return requestKey.MatchString(value) && value != "." && value != ".."
}

func exact(n int) cobra.PositionalArgs {
	return validatedArgs(cobra.ExactArgs(n), n)
}

func validatedArgs(count cobra.PositionalArgs, identities int) cobra.PositionalArgs {
	return func(c *cobra.Command, a []string) error {
		if err := count(c, a); err != nil {
			return err
		}
		for _, id := range a[:identities] {
			if !safeSegment(id) {
				return errors.New("invalid Sandbox identity")
			}
		}
		return nil
	}
}

func fileArgs(c *cobra.Command, a []string) error {
	if len(a) != 2 || !safeSegment(a[0]) {
		return errors.New("expected a Sandbox ID and workspace path")
	}
	for _, part := range strings.Split(a[1], "/") {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "\\\x00\r\n") {
			return errors.New("invalid workspace path")
		}
	}
	return nil
}
