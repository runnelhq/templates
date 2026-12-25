package catalog

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeRunnel writes a shell script that answers like runnel: its version, a catalog with
// an http connection type, and validate, which checks that both copies of the template
// exist, that the secret is set and that project.yaml has the variable.
const fakeRunnel = `#!/bin/sh
case "$1" in
version) echo v0.1.0-alpha.17 ;;
catalog) echo '{"connectionTypes":[{"type":"http","schema":{"properties":{"token":{"type":"string","format":"runnel-secret"},"headers":{"type":"object","format":"runnel-secret"}}}}]}' ;;
validate)
  for f in first/first.trigger.yaml second-one/second-one.trigger.yaml first/first.workflow.yaml second-one/second-one.workflow.yaml; do
    [ -f "$f" ] || { echo "$f: error: missing"; exit 1; }
  done
  [ "$HOOK_SECRET" = "placeholder-for-validate" ] || { echo "first/first.trigger.yaml:1:1: error: secret HOOK_SECRET is not set"; exit 1; }
  grep -q '^  URL: https://example.com/$' project.yaml || { echo "project.yaml: error: no URL"; exit 1; }
  grep -q 'FAIL_HERE' first/first.workflow.yaml && { echo "first/first.workflow.yaml:3:1: error: invalid"; exit 1; }
  exit 0 ;;
test)
  for f in first/first.test.yaml second-one/second-one.test.yaml; do
    [ -f "$f" ] || { echo "$f: missing"; exit 1; }
  done
  grep -q 'WRONG' first/first.test.yaml && { echo "FAILED first/first.test.yaml (workflow first)"; exit 1; }
  echo "2 tests: 2 passed"; exit 0 ;;
*) exit 2 ;;
esac
`

func newFake(t *testing.T) (*Runnel, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake runnel is a shell script")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "runnel"), []byte(fakeRunnel), 0o755); err != nil {
		t.Fatal(err)
	}
	// A relative path, as in the CI: validate runs in another folder.
	t.Chdir(dir)
	r, err := NewRunnel(context.Background(), "./runnel")
	if err != nil {
		t.Fatal(err)
	}
	return r, dir
}

func TestValidate(t *testing.T) {
	r, _ := newFake(t)
	if r.Version != "v0.1.0-alpha.17" {
		t.Fatalf("version %q", r.Version)
	}
	repo := writeRepo(t, map[string]map[string]string{"demo": goodFiles()})
	rp, err := Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	tpl := rp.Templates[0]
	if !r.Applies(tpl) {
		t.Fatal("template with the same minVersion does not apply")
	}
	if problems := r.Validate(context.Background(), tpl); len(problems) > 0 {
		t.Fatalf("problems: %v", problems)
	}

	tpl.Content["files/{name}/{name}.workflow.yaml"] = append(tpl.Content["files/{name}/{name}.workflow.yaml"], []byte("# FAIL_HERE\n")...)
	problems := r.Validate(context.Background(), tpl)
	if len(problems) != 1 || !strings.Contains(problems[0].Text, "first/first.workflow.yaml:3:1: error: invalid") {
		t.Fatalf("want the error of validate, got %v", problems)
	}

	tpl.MinVersion = "v0.1.0-alpha.18"
	if r.Applies(tpl) {
		t.Fatal("template with a newer minVersion applies")
	}
}

func TestValidateRunsTests(t *testing.T) {
	r, _ := newFake(t)
	f := goodFiles()
	withTest(f, "")
	rp, err := Load(writeRepo(t, map[string]map[string]string{"demo": f}))
	if err != nil {
		t.Fatal(err)
	}
	tpl := rp.Templates[0]
	if problems := r.Validate(context.Background(), tpl); len(problems) > 0 {
		t.Fatalf("problems: %v", problems)
	}
	test := "files/{name}/{name}.test.yaml"
	tpl.Content[test] = append(tpl.Content[test], []byte("# WRONG\n")...)
	problems := r.Validate(context.Background(), tpl)
	if len(problems) != 1 || !strings.Contains(problems[0].Text, "test (created as first and second-one): FAILED first/first.test.yaml") {
		t.Fatalf("want the failed test, got %v", problems)
	}
}

func TestValidateConnectionSecrets(t *testing.T) {
	r, _ := newFake(t)
	f := goodFiles()
	conn := "kind: Connection\napiVersion: runnel/v1\ntype: http\nwith:\n  baseUrl: ${URL}\n  auth: bearer\n  token: ${env:TOKEN}\n  headers:\n    Accept: application/json\n"
	f["files/{name}/{name}.connection.yaml"] = conn
	f["template.yaml"] = strings.Replace(f["template.yaml"], "variables:", "  - path: \"{name}/{name}.connection.yaml\"\nvariables:", 1)
	rp, err := Load(writeRepo(t, map[string]map[string]string{"demo": f}))
	if err != nil {
		t.Fatal(err)
	}
	problems := r.Validate(context.Background(), rp.Templates[0])
	if len(problems) != 2 || !strings.Contains(problems[0].Text, "with.token of a http connection must be a reference") {
		t.Fatalf("want the token of both copies, got %v", problems)
	}
}
