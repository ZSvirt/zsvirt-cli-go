package sandbox

import (
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
	sdk "github.com/terraform-zstack-modules/zsvirt-sdk-go/pkg/client"
)

type reclamation struct {
	SandboxID   string     `json:"sandboxId" yaml:"sandboxId"`
	Accepted    bool       `json:"accepted" yaml:"accepted"`
	ReclaimedAt *time.Time `json:"reclaimedAt,omitempty" yaml:"reclaimedAt,omitempty"`
	State       string     `json:"state,omitempty" yaml:"state,omitempty"`
}

func (s *settings) addLifecycle(top *cobra.Command) {
	var ttl int
	var reference string
	create := s.add(top, "create TEMPLATE", "Create a sandbox from an approved template", exact(1), true,
		func(c *cobra.Command, client *sdk.SandboxClient, a []string) error {
			opts := sdk.SandboxCreateOptions{TemplateVersion: a[0], Reference: reference}
			if c.Flags().Changed("ttl-seconds") {
				opts.TTLSeconds = &ttl
			}
			value, err := client.CreateWithOptions(c.Context(), opts, s.key)
			return result(c, value, err)
		})
	create.Flags().IntVar(&ttl, "ttl-seconds", 900, "Absolute time to live in seconds (1–3600)")
	create.Flags().StringVar(&reference, "reference", "", "Tenant search label for the instance")
	create.Args = func(c *cobra.Command, a []string) error {
		if ttl < 1 || ttl > 3600 || len(reference) > 96 {
			return output.Failure(output.Usage, "Invalid TTL or reference.")
		}
		return exact(1)(c, a)
	}

	var limit, start int
	var filter string
	list := s.add(top, "list", "List one page of visible sandboxes", cobra.NoArgs, false,
		func(c *cobra.Command, client *sdk.SandboxClient, _ []string) error {
			if limit < 1 || limit > 100 || start < 0 || len(filter) > 96 {
				return output.Failure(output.Usage, "Use a page limit of 1–100, a nonnegative start and a reference of at most 96 bytes.")
			}
			value, err := client.List(c.Context(), filter, limit, start)
			return result(c, value, err)
		})
	list.Flags().IntVar(&limit, "limit", 50, "Maximum rows in this page (1–100)")
	list.Flags().IntVar(&start, "start", 0, "Zero-based offset of the page")
	list.Flags().StringVar(&filter, "reference", "", "Filter by exact tenant reference")

	s.add(top, "get SANDBOX", "Read the recorded sandbox metadata", exact(1), false,
		func(c *cobra.Command, client *sdk.SandboxClient, a []string) error {
			value, err := client.Get(c.Context(), a[0])
			return result(c, value, err)
		})
	connect := func(c *cobra.Command, client *sdk.SandboxClient, a []string) error {
		value, err := client.Connect(c.Context(), a[0])
		return result(c, value, err)
	}
	s.add(top, "connect SANDBOX", "Check the existing guest connection and protocol version", exact(1), false, connect)
	s.add(top, "wait SANDBOX", "Wait for the guest protocol handshake", exact(1), false,
		func(c *cobra.Command, client *sdk.SandboxClient, a []string) error {
			if err := client.WaitReady(c.Context(), a[0]); err != nil {
				return err
			}
			return connect(c, client, a)
		})

	var wait bool
	destroy := s.add(top, "destroy SANDBOX", "Request sandbox reclamation", exact(1), true,
		func(c *cobra.Command, client *sdk.SandboxClient, a []string) error {
			if err := client.Destroy(c.Context(), a[0], s.key); err != nil {
				return err
			}
			receipt := reclamation{SandboxID: a[0], Accepted: true}
			if wait {
				value, err := waitReclamation(c, client, a[0])
				receipt.ReclaimedAt, receipt.State = value.ReclaimedAt, value.State
				if printErr := show(c, receipt); printErr != nil {
					return printErr
				}
				return err
			}
			return show(c, receipt)
		})
	destroy.Flags().BoolVar(&wait, "wait", false, "Read back reclamation after acceptance")
}

func waitReclamation(c *cobra.Command, client *sdk.SandboxClient, id string) (sdk.SandboxDescription, error) {
	ctx := c.Context()
	poll := time.NewTicker(time.Second)
	defer poll.Stop()
	for {
		value, err := client.Get(ctx, id)
		if err != nil {
			return value, err
		}
		if value.ReclaimedAt != nil && (value.State == "Destroyed" || value.State == "Expired") {
			return value, nil
		}
		select {
		case <-poll.C:
		case <-ctx.Done():
			return value, ctx.Err()
		}
	}
}
