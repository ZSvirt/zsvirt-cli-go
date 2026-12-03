package command

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/skill"
)

func (o *options) skillCommand() *cobra.Command {
	root := &cobra.Command{Use: "skill", Short: "Install or export the bundled ZSVirt operations Skill"}
	install := &cobra.Command{Use: "install", Short: "Install the local operations Skill or preview its destination", Args: cobra.NoArgs}
	flags := install.Flags()
	agent := flags.String("agent", "", "Agent (codex, claude-code, cursor, copilot, deepcode or custom)")
	scope := flags.String("scope", "user", "Installation scope (user or project)")
	project := flags.String("project", "", "Existing project folder for project scope")
	dest := flags.String("dest", "", "Override the destination's Skill parent directory")
	replace := flags.Bool("replace", false, "Back up the existing directory and install the bundled version")
	preview := flags.Bool("dry-run", false, "Check the destination without writing")
	install.RunE = func(cmd *cobra.Command, _ []string) error {
		target, err := skill.Target(*agent, *scope, *project, *dest)
		if err != nil {
			return err
		}
		result, err := skill.Install(target, *replace, *preview)
		if err != nil && result.Backup == "" {
			return err
		}
		if printErr := o.print(cmd, result, func(w io.Writer) error {
			return output.YAML(w, result)
		}); printErr != nil {
			return printErr
		}
		return err
	}
	export := &cobra.Command{Use: "export", Short: "Export a ZIP for local WorkBuddy Skill import", Args: cobra.NoArgs}
	exportAgent := export.Flags().String("agent", "workbuddy", "Import target")
	file := export.Flags().String("file", "", "Path to a new ZIP file")
	export.RunE = func(cmd *cobra.Command, _ []string) error {
		if *exportAgent != "workbuddy" || strings.TrimSpace(*file) == "" || !strings.EqualFold(filepath.Ext(*file), ".zip") {
			return output.Failure(output.Usage, "Export requires agent workbuddy and a new .zip destination in --file.")
		}
		if err := skill.ExportWorkBuddy(*file); err != nil {
			return err
		}
		return o.print(cmd, map[string]string{"file": *file, "agent": *exportAgent}, func(w io.Writer) error {
			_, err := fmt.Fprintln(w, *file)
			return err
		})
	}
	root.AddCommand(install, export)
	return root
}
