// Package skill installs or exports the operation instructions bundled with zsvirt.
package skill

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"errors"
	"os"
	"path/filepath"

	"github.com/gofrs/flock"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
	"gopkg.in/yaml.v3"
)

const Name = "zsvirt-operations"

//go:embed zsvirt-operations/SKILL.md
var manifest []byte

var agentDirectories = map[string][2]string{
	"codex":       {".agents/skills", ".agents/skills"},
	"claude-code": {".claude/skills", ".claude/skills"},
	"cursor":      {".cursor/skills", ".cursor/skills"},
	"copilot":     {".copilot/skills", ".github/skills"},
	"deepcode":    {".agents/skills", ".deepcode/skills"},
	"custom":      {"", ""},
}

type Installation struct {
	Destination string `json:"destination" yaml:"destination"`
	Backup      string `json:"backup,omitempty" yaml:"backup,omitempty"`
	DryRun      bool   `json:"dryRun" yaml:"dryRun"`
}

func Target(agent, scope, project, dest string) (string, error) {
	directories, known := agentDirectories[agent]
	if !known || scope != "user" && scope != "project" {
		return "", output.Failure(output.Usage, "Specify a supported agent and user or project scope.")
	}
	if dest != "" {
		return absoluteTarget(dest)
	}
	if agent == "custom" {
		return "", output.Failure(output.Usage, "Custom installation requires a Skill parent directory in --dest.")
	}
	if scope == "project" {
		projectInfo, err := os.Stat(project)
		if err != nil || !projectInfo.IsDir() {
			return "", output.Failure(output.Usage, "Project scope requires an existing project directory in --project.")
		}
		return absoluteTarget(filepath.Join(project, filepath.FromSlash(directories[1])))
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", output.Failure(output.General, "The home directory could not be resolved. Specify --dest.")
	}
	return absoluteTarget(filepath.Join(home, filepath.FromSlash(directories[0])))
}

func absoluteTarget(parent string) (string, error) {
	target, err := filepath.Abs(filepath.Join(parent, Name))
	if err != nil {
		return "", output.Failure(output.Usage, "Could not resolve the Skill destination.")
	}
	return target, nil
}

func Install(target string, replace, dryRun bool) (Installation, error) {
	result := Installation{Destination: target, DryRun: dryRun}
	if _, err := checkTarget(target, replace); err != nil || dryRun {
		return result, err
	}

	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return result, output.Failure(output.Write, "Could not create the parent Skill directory.")
	}
	lock := flock.New(filepath.Join(parent, "."+Name+".install.lock"), flock.SetPermissions(0600))
	acquired, err := lock.TryLock()
	if err != nil {
		return result, output.Failure(output.Write, "Could not lock the Skill destination.")
	}
	if !acquired {
		return result, output.Failure(output.Conflict, "Another installation is using this Skill destination.")
	}
	defer lock.Close()

	exists, err := checkTarget(target, replace)
	if err != nil {
		return result, err
	}
	stage, err := os.MkdirTemp(parent, "."+Name+"-stage-")
	if err != nil {
		return result, output.Failure(output.Write, "Could not stage the bundled Skill.")
	}
	defer os.RemoveAll(stage)
	if err := os.WriteFile(filepath.Join(stage, "SKILL.md"), manifest, 0600); err != nil {
		return result, output.Failure(output.Write, "Could not prepare the bundled Skill manifest.")
	}
	if exists {
		backupSlot, err := os.MkdirTemp(parent, "."+Name+"-backup-")
		if err != nil {
			return result, output.Failure(output.Write, "Could not prepare a backup directory.")
		}
		backup := filepath.Join(backupSlot, Name)
		if err := os.Rename(target, backup); err != nil {
			_ = os.Remove(backupSlot)
			return result, output.Failure(output.Write, "Could not preserve the existing Skill installation.")
		}
		result.Backup = backup
	}
	if err := os.Rename(stage, target); err != nil {
		if result.Backup != "" {
			if restoreErr := os.Rename(result.Backup, target); restoreErr != nil {
				return result, output.Failure(output.Write, "Installation failed and the previous Skill remains in the reported backup directory.")
			}
			_ = os.Remove(filepath.Dir(result.Backup))
			result.Backup = ""
		}
		return result, output.Failure(output.Write, "Could not install the bundled Skill.")
	}
	return result, nil
}

func checkTarget(target string, replace bool) (bool, error) {
	info, err := os.Lstat(target)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, output.Failure(output.Write, "Could not inspect the existing Skill destination.")
	}
	if !info.IsDir() {
		return false, output.Failure(output.Conflict, "Existing Skill destination must be a regular directory.")
	}
	if !replace {
		return true, output.Failure(output.Conflict, "Skill destination already exists. Use --replace to keep a backup and install the bundled version.")
	}
	return true, nil
}

func ExportWorkBuddy(path string) error {
	data, err := workBuddyManifest()
	if err != nil {
		return err
	}
	var buffer bytes.Buffer
	z := zip.NewWriter(&buffer)
	entry, err := z.Create(Name + "/SKILL.md")
	if err != nil {
		return output.Failure(output.General, "Could not create the WorkBuddy ZIP entry.")
	}
	if _, err := entry.Write(data); err != nil {
		return output.Failure(output.General, "Could not archive the bundled Skill.")
	}
	if err := z.Close(); err != nil {
		return output.Failure(output.General, "Could not finish the WorkBuddy ZIP.")
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return output.Failure(output.Conflict, "The export path already exists. Choose a new ZIP file.")
	}
	if err != nil {
		return output.Failure(output.Write, "Could not create the Skill ZIP.")
	}
	_, writeErr := file.Write(buffer.Bytes())
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(path)
		return output.Failure(output.Write, "Could not write the Skill ZIP.")
	}
	return nil
}

func workBuddyManifest() ([]byte, error) {
	contents := bytes.ReplaceAll(manifest, []byte("\r\n"), []byte("\n"))
	front, body, found := bytes.Cut(bytes.TrimPrefix(contents, []byte("---\n")), []byte("\n---\n"))
	var metadata struct {
		Name        string            `yaml:"name"`
		Description string            `yaml:"description"`
		Metadata    map[string]string `yaml:"metadata"`
	}
	if !found || yaml.Unmarshal(front, &metadata) != nil || metadata.Name != Name ||
		metadata.Description == "" || metadata.Metadata["version"] == "" {
		return nil, output.Failure(output.General, "The bundled Skill manifest is invalid.")
	}
	const descriptionZH = "使用 zsvirt 和 PowerShell 检查 ZSVirt 资源、关系、容量及任务，执行已授权的资源变更。"
	bundle := map[string]any{
		"name": Name, "description": descriptionZH, "version": metadata.Metadata["version"], "metadata": metadata.Metadata,
		"author": "ZSVirt CLI contributors", "display_name": "ZSVirt 运维", "display_name_en": "ZSVirt Operations",
		"description_zh": descriptionZH, "description_en": metadata.Description,
	}
	header, err := yaml.Marshal(bundle)
	if err != nil {
		return nil, output.Failure(output.General, "Could not prepare WorkBuddy Skill metadata.")
	}
	return bytes.Join([][]byte{[]byte("---\n"), header, []byte("---\n"), body}, nil), nil
}
