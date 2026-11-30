package command

import (
	"fmt"
	"io"
	"sort"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/config"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type contextRow struct {
	Name     string `json:"name" yaml:"name"`
	Current  bool   `json:"current" yaml:"current"`
	Selected bool   `json:"selected" yaml:"selected"`
	Endpoint string `json:"endpoint" yaml:"endpoint"`
	AuthType string `json:"authType" yaml:"authType"`
	Username string `json:"username,omitempty" yaml:"username,omitempty"`
}

func (o *options) configCommand() *cobra.Command {
	root := &cobra.Command{Use: "config", Short: "Manage CLI configuration and contexts"}
	list := &cobra.Command{Use: "get-contexts", Aliases: []string{"contexts"}, Short: "List saved contexts", Args: cobra.NoArgs, RunE: o.listContexts}
	view := &cobra.Command{Use: "view", Short: "Show configuration with credentials redacted", Args: cobra.NoArgs, RunE: o.viewContexts}
	current := &cobra.Command{Use: "current-context", Short: "Print the effective context name", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		name, _, err := o.selected()
		if err != nil {
			return err
		}
		return o.print(cmd, name, func(w io.Writer) error { _, err := fmt.Fprintln(w, name); return err })
	}}
	root.AddCommand(list, view, current,
		o.contextMutation("use-context <name>", 1),
		o.contextMutation("rename-context <old-name> <new-name>", 2),
		o.contextMutation("delete-context <name>", 1),
	)
	return root
}

func (o *options) configSelection(cfg *config.Config) (string, error) {
	if o.context != "" {
		name, _, err := cfg.Select(o.context)
		return name, err
	}
	return cfg.Current, nil
}

func (o *options) listContexts(cmd *cobra.Command, _ []string) error {
	cfg, err := o.store.Load()
	if err != nil {
		return err
	}
	selected, err := o.configSelection(cfg)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(cfg.Contexts))
	for name := range cfg.Contexts {
		names = append(names, name)
	}
	sort.Strings(names)
	rows := make([]contextRow, 0, len(names))
	for _, name := range names {
		entry := cfg.Contexts[name]
		rows = append(rows, contextRow{name, name == cfg.Current, name == selected, displayEndpoint(entry.Endpoint), entry.Type(), entry.Username})
	}
	return o.print(cmd, rows, func(w io.Writer) error {
		table := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
		fmt.Fprintln(table, "NAME\tCURRENT\tSELECTED\tENDPOINT\tAUTH TYPE\tUSERNAME")
		for _, row := range rows {
			fmt.Fprintf(table, "%s\t%t\t%t\t%s\t%s\t%s\n", row.Name, row.Current, row.Selected, row.Endpoint, row.AuthType, row.Username)
		}
		return table.Flush()
	})
}

func (o *options) viewContexts(cmd *cobra.Command, _ []string) error {
	cfg, err := o.store.Load()
	if err != nil {
		return err
	}
	selected, err := o.configSelection(cfg)
	if err != nil {
		return err
	}
	contexts := make(map[string]map[string]string, len(cfg.Contexts))
	for name, entry := range cfg.Contexts {
		contexts[name] = map[string]string{
			"endpoint": displayEndpoint(entry.Endpoint), "auth_type": entry.Type(), "username": entry.Username,
			"password": mask(entry.Password), "access_key_id": mask(entry.AccessKeyID),
			"access_key_secret": mask(entry.AccessKeySecret), "session_uuid": mask(entry.SessionUUID),
		}
	}
	data := map[string]any{"current-context": cfg.Current, "selected-context": selected, "contexts": contexts}
	return o.print(cmd, data, func(w io.Writer) error { return output.YAML(w, data) })
}

func (o *options) contextMutation(usage string, count int) *cobra.Command {
	return &cobra.Command{Use: usage, Args: cobra.ExactArgs(count), RunE: func(cmd *cobra.Command, args []string) error {
		var current string
		err := o.store.Update(cmd.Context(), func(cfg *config.Config) error {
			if _, err := o.configSelection(cfg); err != nil {
				return err
			}
			name := args[0]
			entry, ok := cfg.Contexts[name]
			if !ok {
				return output.Failure(output.NotFound, "The named context does not exist.")
			}
			switch cmd.Name() {
			case "use-context":
				cfg.Current = name
			case "delete-context":
				if cfg.Current == name {
					return output.Failure(output.Conflict, "Switch to another context before deleting the current one.")
				}
				delete(cfg.Contexts, name)
			case "rename-context":
				target := args[1]
				if err := config.ValidateName(target); err != nil {
					return err
				}
				if _, exists := cfg.Contexts[target]; exists {
					return output.Failure(output.Conflict, "The new context name already exists.")
				}
				cfg.Contexts[target] = entry
				delete(cfg.Contexts, name)
				if cfg.Current == name {
					cfg.Current = target
				}
			}
			current = cfg.Current
			return nil
		})
		if err != nil {
			return err
		}
		data := map[string]string{"action": cmd.Name(), "context": args[0], "currentContext": current}
		return o.print(cmd, data, func(w io.Writer) error { _, err := fmt.Fprintf(w, "%s: %s\n", cmd.Name(), args[0]); return err })
	}}
}

func mask(value string) string {
	if value != "" {
		return "*****"
	}
	return ""
}

func displayEndpoint(address string) string {
	if _, err := management.ParseEndpoint(address); err != nil {
		return "<invalid endpoint>"
	}
	return address
}
