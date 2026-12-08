package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func demoRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	wf := "kind: Workflow\napiVersion: runnel/v1\ndescription: Runs {name}\nactions:\n  - id: start\n    type: core.start\n"
	writeFile(t, filepath.Join(root, "demo", "template.yaml"), "id: demo\nname: Demo\ndescription: A demo.\nkind: workflow\nminVersion: v0.1.0-alpha.17\nfiles:\n  - path: workflows/{name}.workflow.yaml\n")
	writeFile(t, filepath.Join(root, "demo", "recipe.md"), "# Demo\n\n## What it creates\n\n```yaml file=workflows/{name}.workflow.yaml\n"+wf+"```\n\n## Setup\n\nNothing.\n\n## Try it\n\nRun it.\n")
	writeFile(t, filepath.Join(root, "demo", "files", "workflows", "{name}.workflow.yaml"), wf)
	return root
}

func runCmd(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	err := run(context.Background(), args, &out, &errOut)
	return out.String() + errOut.String(), err
}

func TestIndexThenCheck(t *testing.T) {
	root := demoRepo(t)
	if out, err := runCmd(t, "-root", root, "check"); !errors.Is(err, errProblems) || !strings.Contains(out, "index.json: error: cannot be read") {
		t.Fatalf("check without index: %v\n%s", err, out)
	}
	if out, err := runCmd(t, "-root", root, "index"); err != nil {
		t.Fatalf("index: %v\n%s", err, out)
	}
	if out, err := runCmd(t, "-root", root, "check"); err != nil {
		t.Fatalf("check: %v\n%s", err, out)
	}
	writeFile(t, filepath.Join(root, "demo", "template.yaml"), "id: demo\nname: Demo 2\ndescription: A demo.\nkind: workflow\nminVersion: v0.1.0-alpha.17\nfiles:\n  - path: workflows/{name}.workflow.yaml\n")
	if out, err := runCmd(t, "-root", root, "check"); !errors.Is(err, errProblems) || !strings.Contains(out, "is out of date") {
		t.Fatalf("check after a change: %v\n%s", err, out)
	}
}

func TestIndexRefusesProblems(t *testing.T) {
	root := demoRepo(t)
	writeFile(t, filepath.Join(root, "demo", "files", "workflows", "extra.yaml"), "x: 1\n")
	out, err := runCmd(t, "-root", root, "index")
	if !errors.Is(err, errProblems) || !strings.Contains(out, "index.json was not written") {
		t.Fatalf("index with problems: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(root, "index.json")); err == nil {
		t.Fatal("index.json was written")
	}
}

func TestVersionsAndRender(t *testing.T) {
	root := demoRepo(t)
	out, err := runCmd(t, "-root", root, "versions")
	if err != nil || out != "v0.1.0-alpha.17\n" {
		t.Fatalf("versions: %v %q", err, out)
	}
	project := t.TempDir()
	if out, err := runCmd(t, "-root", root, "render", "demo", project, "--name", "orders"); err != nil {
		t.Fatalf("render: %v\n%s", err, out)
	}
	b, err := os.ReadFile(filepath.Join(project, "workflows", "orders.workflow.yaml"))
	if err != nil || !strings.Contains(string(b), "description: Runs orders") {
		t.Fatalf("rendered file: %v\n%s", err, b)
	}
}

func TestUsage(t *testing.T) {
	var ue usageError
	for _, args := range [][]string{{}, {"nope"}, {"validate"}, {"render", "demo"}, {"probe"}, {"check", "extra"}} {
		if _, err := runCmd(t, append([]string{"-root", demoRepo(t)}, args...)...); !errors.As(err, &ue) {
			t.Errorf("%v: want a usage error, got %v", args, err)
		}
	}
}
