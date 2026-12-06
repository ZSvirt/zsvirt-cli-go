package sandbox

import (
	"encoding/json"
	"io"
	"os"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
	sdk "github.com/terraform-zstack-modules/zsvirt-sdk-go/pkg/client"
)

func (s *settings) addWorkspace(top *cobra.Command) {
	s.add(top, "write SANDBOX NAME", "Write a file atomically from raw stdin", fileArgs, true,
		func(c *cobra.Command, client *sdk.SandboxClient, a []string) error {
			data, err := io.ReadAll(io.LimitReader(c.InOrStdin(), sdk.SandboxFileLimit+1))
			if err != nil {
				return output.Failure(output.Usage, "Unable to read file input.")
			}
			if len(data) > sdk.SandboxFileLimit {
				return output.Failure(output.Usage, "Sandbox file exceeds 8 MiB.")
			}
			hash, err := client.WriteFile(c.Context(), a[0], a[1], s.key, data)
			return result(c, map[string]string{"sha256": hash}, err)
		})
	s.add(top, "read SANDBOX NAME", "Emit verified raw file bytes on stdout in all output modes", fileArgs, false,
		func(c *cobra.Command, client *sdk.SandboxClient, a []string) error {
			file, err := os.CreateTemp("", "zsvirt-read-*")
			if err != nil {
				return output.Failure(output.Write, "Unable to open a private temporary file.")
			}
			defer os.Remove(file.Name())
			defer file.Close()
			if err := client.DownloadFile(c.Context(), a[0], a[1], file); err != nil {
				return err
			}
			if _, err := file.Seek(0, io.SeekStart); err != nil {
				return output.Failure(output.Write, "Unable to rewind the verified download.")
			}
			if _, err := io.Copy(c.OutOrStdout(), file); err != nil {
				return output.Failure(output.Write, "Unable to write verified file bytes.")
			}
			return nil
		})
}

func (s *settings) addExecution(top *cobra.Command) {
	var detach bool
	exec := s.add(top, "exec SANDBOX -- PROGRAM [ARG...]", "Execute argv in the guest and report its result",
		validatedArgs(cobra.MinimumNArgs(2), 1), true,
		func(c *cobra.Command, client *sdk.SandboxClient, a []string) error {
			if detach {
				value, err := client.StartExecution(c.Context(), a[0], s.key, a[1:])
				return result(c, value, err)
			}
			value, err := client.Exec(c.Context(), a[0], s.key, a[1:])
			if err == nil || value.ExecutionID != "" {
				if printErr := show(c, value); printErr != nil {
					return printErr
				}
			}
			if err != nil {
				return err
			}
			return executionStatus(value)
		})
	exec.Flags().BoolVar(&detach, "detach", false, "Return the execution identity without waiting")
	s.add(top, "execution SANDBOX EXECUTION", "Read the retained execution result and stderr", exact(2), false,
		func(c *cobra.Command, client *sdk.SandboxClient, a []string) error {
			value, err := client.Execution(c.Context(), a[0], a[1])
			return result(c, value, err)
		})
	var after uint64
	events := s.add(top, "events SANDBOX EXECUTION", "Stream execution events as NDJSON in all output modes", exact(2), false,
		func(c *cobra.Command, client *sdk.SandboxClient, a []string) error {
			enc := json.NewEncoder(c.OutOrStdout())
			_, err := client.Subscribe(c.Context(), a[0], a[1], after, func(event sdk.SandboxEvent) error {
				if err := enc.Encode(event); err != nil {
					return output.Failure(output.Write, "Unable to write an execution event.")
				}
				return nil
			})
			return err
		})
	events.Flags().Uint64Var(&after, "after", 0, "Last processed event cursor")
	s.add(top, "cancel SANDBOX EXECUTION", "Cancel the specified execution", exact(2), true,
		func(c *cobra.Command, client *sdk.SandboxClient, a []string) error {
			value, err := client.CancelExecution(c.Context(), a[0], a[1], s.key)
			return result(c, value, err)
		})
}

func executionStatus(value sdk.SandboxExecution) error {
	switch value.State {
	case "Exited":
		if value.ExitCode == 0 {
			return nil
		}
		return output.Failure(output.GuestFailed, "Guest command exited nonzero. Read its retained execution result.")
	case "Cancelled":
		return output.Failure(output.GuestCanceled, "Guest execution was canceled.")
	case "TimedOut":
		return output.Failure(output.GuestTimedOut, "Guest execution timed out.")
	default:
		return output.Failure(output.GuestUnknown, "Guest execution outcome is unknown. Query the same execution.")
	}
}
