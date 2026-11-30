package command

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type check struct {
	Name    string      `json:"name" yaml:"name"`
	Status  string      `json:"status" yaml:"status"`
	Code    output.Code `json:"code,omitempty" yaml:"code,omitempty"`
	Message string      `json:"message" yaml:"message"`
}

type report struct {
	Context string  `json:"context" yaml:"context"`
	OK      bool    `json:"ok" yaml:"ok"`
	Checks  []check `json:"checks" yaml:"checks"`
}

func (o *options) doctorCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "doctor", Short: "Check configuration and API access without changing credentials", Args: cobra.NoArgs, RunE: o.doctor}
	cmd.Flags().Bool("offline", false, "Check local configuration without contacting the server")
	cmd.Flags().Duration("request-timeout", authTimeout, "Deadline for remote diagnostic checks")
	return cmd
}

func (o *options) doctor(cmd *cobra.Command, _ []string) error {
	timeout, _ := cmd.Flags().GetDuration("request-timeout")
	if timeout <= 0 {
		return output.Failure(output.Usage, "Expected a positive --request-timeout.")
	}
	name, entry, err := o.selected()
	if err != nil {
		return err
	}
	result := report{Context: name, OK: true}
	offline, _ := cmd.Flags().GetBool("offline")
	var failure error
	record := func(name string, err error, message string) {
		row := check{Name: name, Status: "passed", Message: message}
		if err != nil {
			row.Status = "failed"
			if typed, ok := err.(*output.Error); ok {
				row.Code, row.Message = typed.Code, typed.Message
			}
			if failure == nil {
				failure = err
			}
			result.OK = false
		}
		result.Checks = append(result.Checks, row)
	}
	endpoint, err := management.ParseEndpoint(entry.Endpoint)
	record("endpoint", err, "Endpoint syntax is valid.")
	var credentialsErr error
	if !entry.HasCredentials() {
		credentialsErr = output.Failure(output.Auth, "The context has no usable saved credentials.")
	}
	record("credentials", credentialsErr, "Credentials are configured.")
	if offline {
		result.Checks = append(result.Checks, check{Name: "api", Status: "skipped", Message: "Offline mode. No network requests performed."})
	} else if failure == nil {
		ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
		defer cancel()
		err := management.Probe(ctx, endpoint, entry, func() { record("session", nil, "The saved session is valid.") })
		record("api", err, "The zone query is available.")
	}
	if err := o.print(cmd, result, func(w io.Writer) error {
		for _, row := range result.Checks {
			if _, err := fmt.Fprintf(w, "%s\t%s\t%s\n", row.Name, row.Status, row.Message); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	return failure
}
