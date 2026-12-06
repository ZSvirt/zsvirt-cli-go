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
	root := &cobra.Command{Use: "skill", Short: "Install or export a bundled ZSVirt Skill"}
	name := root.PersistentFlags().String("name", skill.Name, "Bundled Skill (zsvirt-operations or zsvirt-sandbox)")
	install := &cobra.Command{Use: "install", Short: "Install the selected Skill or preview its destination", Args: cobra.NoArgs}
	flags := install.Flags()
	agent := flags.String("agent", "", "Agent (codex, claude-code, cursor, copilot, deepcode or custom)")
	scope := flags.String("scope", "user", "Installation scope (user or project)")
	project := flags.String("project", "", "Existing project folder for project scope")
	dest := flags.String("dest", "", "Override the destination's Skill parent directory")
	replace := flags.Bool("replace", false, "Back up the existing directory and install the bundled version")
	preview := flags.Bool("dry-run", false, "Check the destination without writing")
	install.RunE = func(cmd *cobra.Command, _ []string) error {
		bundle, err := skill.Lookup(*name)
		if err != nil {
			return err
		}
		target, err := bundle.Target(*agent, *scope, *project, *dest)
		if err != nil {
			return err
		}
		result, err := bundle.Install(target, *replace, *preview)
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
	exportPreview := export.Flags().Bool("dry-run", false, "Preview the archive destination without writing")
	export.RunE = func(cmd *cobra.Command, _ []string) error {
		bundle, err := skill.Lookup(*name)
		if err != nil {
			return err
		}
		if *exportAgent != "workbuddy" || strings.TrimSpace(*file) == "" || !strings.EqualFold(filepath.Ext(*file), ".zip") {
			return output.Failure(output.Usage, "Export requires agent workbuddy and a new .zip destination in --file.")
		}
		if err := bundle.ExportWorkBuddy(*file, *exportPreview); err != nil {
			return err
		}
		result := map[string]any{"file": *file, "agent": *exportAgent}
		if *exportPreview {
			result["dryRun"] = true
		}
		return o.print(cmd, result, func(w io.Writer) error {
			_, err := fmt.Fprintln(w, *file)
			return err
		})
	}
	root.AddCommand(install, export)
	return root
}
