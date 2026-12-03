package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestSkillCLI(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "unexpected-config-directory")
	if err := os.Mkdir(config, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ZSVIRT_CONFIG", config)
	binary := testCLI(t, dir)
	run := func(args ...string) result {
		return binary("", append([]string{"-o", "json", "--error-format", "json"}, args...)...)
	}
	const name = "zsvirt-operations"
	parent := filepath.Join(dir, "custom-parent")
	target := filepath.Join(parent, name)
	install := func(flags ...string) result {
		return run(append([]string{"skill", "install", "--agent", "custom", "--dest", parent}, flags...)...)
	}
	type installation struct {
		Destination string
		Backup      string
		DryRun      bool
	}
	decode := func(value result) installation {
		t.Helper()
		value.check(t, 0)
		var got installation
		if err := json.Unmarshal([]byte(value.out), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	preview := decode(install("--dry-run"))
	if !preview.DryRun || preview.Destination != target || preview.Backup != "" {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	if _, err := os.Stat(parent); !os.IsNotExist(err) {
		t.Fatal("preview created a directory")
	}

	var installers sync.WaitGroup
	results := make(chan result, 2)
	for range 2 {
		installers.Add(1)
		go func() {
			defer installers.Done()
			results <- install()
		}()
	}
	installers.Wait()
	close(results)
	var completed int
	for got := range results {
		if got.code == 0 {
			completed++
			if installed := decode(got); installed.Destination != target || installed.DryRun || installed.Backup != "" {
				t.Fatalf("unexpected first installation: %+v", installed)
			}
		} else {
			got.diagnostic(t, 5, "conflict")
		}
	}
	if completed != 1 {
		t.Fatalf("expected exactly one installer, got %d", completed)
	}
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	original := read(filepath.Join(target, "SKILL.md"))
	sentinel := []byte("example user-edited skill")
	if err := os.WriteFile(filepath.Join(target, "SKILL.md"), sentinel, 0600); err != nil {
		t.Fatal(err)
	}
	install().diagnostic(t, 5, "conflict")
	if preview := decode(install("--replace", "--dry-run")); !preview.DryRun || preview.Backup != "" {
		t.Fatalf("unexpected upgrade preview: %+v", preview)
	}
	if !bytes.Equal(read(filepath.Join(target, "SKILL.md")), sentinel) {
		t.Fatal("preview changed the installed skill")
	}
	replaced := decode(install("--replace"))
	if replaced.Backup == "" || !bytes.Equal(read(filepath.Join(replaced.Backup, "SKILL.md")), sentinel) ||
		!bytes.Equal(read(filepath.Join(target, "SKILL.md")), original) {
		t.Fatal("upgrade did not preserve the previous bytes and restore the bundled version")
	}

	run("skill", "install", "--agent", "codex", "--scope", "project").diagnostic(t, 2, "invalid_arguments")
	project := decode(run("skill", "install", "--agent", "codex", "--scope", "project", "--project", dir, "--dry-run"))
	if project.Destination != filepath.Join(dir, ".agents", "skills", name) {
		t.Fatalf("unexpected project installation: %+v", project)
	}

	destination := filepath.Join(dir, "example-operations.zip")
	run("skill", "export", "--file", destination, "--agent", "codex").diagnostic(t, 2, "invalid_arguments")
	run("skill", "export", "--file", destination).check(t, 0)
	run("skill", "export", "--file", destination).diagnostic(t, 5, "conflict")
	bundle, err := zip.OpenReader(destination)
	if err != nil {
		t.Fatal(err)
	}
	defer bundle.Close()
	if len(bundle.File) != 1 || bundle.File[0].Name != name+"/SKILL.md" {
		t.Fatal("export did not use the expected Skill layout")
	}
	entry, err := bundle.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer entry.Close()
	data, err := io.ReadAll(entry)
	if err != nil {
		t.Fatal(err)
	}
	header, body, ok := strings.Cut(strings.TrimPrefix(string(data), "---\n"), "\n---\n")
	_, originalBody, originalOK := strings.Cut(strings.ReplaceAll(string(original), "\r\n", "\n"), "\n---\n")
	var meta map[string]any
	if !ok || !originalOK || body != originalBody || yaml.Unmarshal([]byte(header), &meta) != nil ||
		meta["name"] != name || meta["version"] != "1.0.0" ||
		meta["description_en"] == "" || meta["description_zh"] == "" ||
		meta["display_name_en"] != "ZSVirt Operations" {
		t.Fatalf("unexpected WorkBuddy Skill manifest: %+v", meta)
	}
}
