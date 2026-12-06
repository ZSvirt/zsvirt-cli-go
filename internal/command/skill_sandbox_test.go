package command

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSandboxSkillSelection(t *testing.T) {
	project := t.TempDir()
	target := filepath.Join(project, ".agents", "skills")
	install := []string{"skill", "install", "--agent", "codex", "--scope", "project", "--project", project}
	run := func(code int, args ...string) string {
		t.Helper()
		var out, stderr bytes.Buffer
		if got := Execute(context.Background(), args, nil, &out, &stderr, "test", "fixture"); code != got {
			t.Fatalf("args %v: expected %d, got %d: %s", args, code, got, stderr.String())
		}
		return out.String()
	}
	with := func(add ...string) []string {
		return append(append([]string{}, install...), add...)
	}
	run(2, with("--name", "../unknown")...)
	run(0, with("--name", "zsvirt-sandbox", "--dry-run")...)
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("preview or invalid name wrote a directory: %v", err)
	}
	run(0, install...)
	run(0, with("--name", "zsvirt-sandbox")...)
	defaultFile := filepath.Join(target, "zsvirt-operations", "SKILL.md")
	sandboxFile := filepath.Join(target, "zsvirt-sandbox", "SKILL.md")
	ops, err := os.ReadFile(defaultFile)
	if err != nil || !bytes.Contains(ops, []byte("name: zsvirt-operations")) {
		t.Fatalf("default Skill unavailable: %v", err)
	}
	sb, err := os.ReadFile(sandboxFile)
	if err != nil || !bytes.Contains(sb, []byte("name: zsvirt-sandbox")) {
		t.Fatalf("Sandbox Skill unavailable: %v", err)
	}
	if err := os.WriteFile(sandboxFile, []byte("old sandbox skill"), 0600); err != nil {
		t.Fatal(err)
	}
	run(0, with("--name", "zsvirt-sandbox", "--replace")...)
	backup, err := filepath.Glob(filepath.Join(target, ".zsvirt-sandbox-backup-*", "zsvirt-sandbox", "SKILL.md"))
	if err != nil || len(backup) != 1 {
		t.Fatalf("expected backup for Sandbox Skill: %v %v", backup, err)
	}
	old, _ := os.ReadFile(backup[0])
	installed, _ := os.ReadFile(sandboxFile)
	opsAfter, _ := os.ReadFile(defaultFile)
	if string(old) != "old sandbox skill" || !bytes.Equal(installed, sb) || !bytes.Equal(opsAfter, ops) {
		t.Fatal("replace did not preserve isolated Skill state")
	}
	file := filepath.Join(project, "skill.zip")
	run(2, "skill", "export", "--name", "invalid", "--file", file)
	run(0, "skill", "export", "--name", "zsvirt-sandbox", "--file", file, "--dry-run")
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("export preview or invalid name wrote a file: %v", err)
	}
	checkZIP := func(name string, args ...string) {
		t.Helper()
		dest := filepath.Join(project, name+".zip")
		run(0, append([]string{"skill", "export", "--file", dest}, args...)...)
		r, err := zip.OpenReader(dest)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		if len(r.File) != 1 || r.File[0].Name != name+"/SKILL.md" {
			t.Fatal("unexpected WorkBuddy archive entries")
		}
		entry, err := r.File[0].Open()
		if err != nil {
			t.Fatal(err)
		}
		defer entry.Close()
		data, err := io.ReadAll(entry)
		if err != nil || !strings.Contains(string(data), "name: "+name) {
			t.Fatal("ZIP manifest identity mismatch")
		}
	}
	checkZIP("zsvirt-operations")
	checkZIP("zsvirt-sandbox", "--name", "zsvirt-sandbox")
}
