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
  for f in triggers/first.trigger.yaml triggers/second-one.trigger.yaml workflows/first.workflow.yaml workflows/second-one.workflow.yaml; do
    [ -f "$f" ] || { echo "$f: error: missing"; exit 1; }
  done
  [ "$HOOK_SECRET" = "placeholder-for-validate" ] || { echo "triggers/first.trigger.yaml:1:1: error: secret HOOK_SECRET is not set"; exit 1; }
  grep -q '^  URL: https://example.com/$' project.yaml || { echo "project.yaml: error: no URL"; exit 1; }
  grep -q 'FAIL_HERE' workflows/first.workflow.yaml && { echo "workflows/first.workflow.yaml:3:1: error: invalid"; exit 1; }
  exit 0 ;;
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

	tpl.Content["files/workflows/{name}.workflow.yaml"] = append(tpl.Content["files/workflows/{name}.workflow.yaml"], []byte("# FAIL_HERE\n")...)
	problems := r.Validate(context.Background(), tpl)
	if len(problems) != 1 || !strings.Contains(problems[0].Text, "workflows/first.workflow.yaml:3:1: error: invalid") {
		t.Fatalf("want the error of validate, got %v", problems)
	}

	tpl.MinVersion = "v0.1.0-alpha.18"
	if r.Applies(tpl) {
		t.Fatal("template with a newer minVersion applies")
	}
}

func TestValidateConnectionSecrets(t *testing.T) {
	r, _ := newFake(t)
	f := goodFiles()
	conn := "kind: Connection\napiVersion: runnel/v1\ntype: http\nwith:\n  baseUrl: ${URL}\n  auth: bearer\n  token: ${env:TOKEN}\n  headers:\n    Accept: application/json\n"
	f["files/connections/{name}.connection.yaml"] = conn
	f["template.yaml"] = strings.Replace(f["template.yaml"], "variables:", "  - path: connections/{name}.connection.yaml\nvariables:", 1)
	rp, err := Load(writeRepo(t, map[string]map[string]string{"demo": f}))
	if err != nil {
		t.Fatal(err)
	}
	problems := r.Validate(context.Background(), rp.Templates[0])
	if len(problems) != 2 || !strings.Contains(problems[0].Text, "with.token of a http connection must be a reference") {
		t.Fatalf("want the token of both copies, got %v", problems)
	}
}
