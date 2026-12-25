package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/goccy/go-yaml"
)

// CheckNames are the names a template is created with for runnel validate: twice into
// the same project, so that two copies must not collide (files, trigger paths,
// connection names).
var CheckNames = []string{"first", "second-one"}

var secretUse = regexp.MustCompile(`\$\{secret:([A-Za-z0-9_.-]+)\}`)

// Runnel runs a Runnel binary to check templates.
type Runnel struct {
	Bin     string
	Version string
	// secretFields are the fields of each connection type that hold secrets (format
	// runnel-secret in runnel catalog --json).
	secretFields map[string][]string
}

// NewRunnel asks the binary for its version and its connection types.
func NewRunnel(ctx context.Context, bin string) (*Runnel, error) {
	// validate runs in a temporary project folder, so a relative path must become absolute.
	if strings.ContainsAny(bin, `/\`) {
		abs, err := filepath.Abs(bin)
		if err != nil {
			return nil, err
		}
		bin = abs
	}
	out, err := run(ctx, "", nil, bin, "version", "--short")
	if err != nil {
		return nil, fmt.Errorf("%s version: %w: %s", bin, err, out)
	}
	r := &Runnel{Bin: bin, Version: strings.TrimSpace(string(out))}
	if !versionPattern.MatchString(r.Version) {
		return nil, fmt.Errorf("%s reports version %q, expected a release like v0.1.0-alpha.17", bin, r.Version)
	}
	out, err = run(ctx, "", nil, bin, "catalog", "--json")
	if err != nil {
		return nil, fmt.Errorf("%s catalog --json: %w", bin, err)
	}
	if r.secretFields, err = secretFields(out); err != nil {
		return nil, fmt.Errorf("%s catalog --json: %w", bin, err)
	}
	return r, nil
}

func secretFields(catalogJSON []byte) (map[string][]string, error) {
	var cat struct {
		ConnectionTypes []struct {
			Type   string `json:"type"`
			Schema struct {
				Properties map[string]struct {
					Type   string `json:"type"`
					Format string `json:"format"`
				} `json:"properties"`
			} `json:"schema"`
		} `json:"connectionTypes"`
	}
	if err := json.Unmarshal(catalogJSON, &cat); err != nil {
		return nil, err
	}
	fields := map[string][]string{}
	for _, ct := range cat.ConnectionTypes {
		for name, p := range ct.Schema.Properties {
			// Fields like headers (an object whose values may be secrets) are left to
			// runnel validate; a field of type string must be a reference.
			if p.Format == "runnel-secret" && p.Type == "string" {
				fields[ct.Type] = append(fields[ct.Type], name)
			}
		}
		slices.Sort(fields[ct.Type])
	}
	return fields, nil
}

// Applies reports whether a template can be offered by this version of Runnel; a release
// candidate counts as its release (TargetVersion).
func (r *Runnel) Applies(t *Template) bool {
	return versionPattern.MatchString(t.MinVersion) && CompareVersions(t.MinVersion, TargetVersion(r.Version)) <= 0
}

// IsTarget reports whether minVersion of the template is the version this Runnel counts
// as: its own version, or the release of a release candidate.
func (r *Runnel) IsTarget(t *Template) bool {
	return t.MinVersion == r.Version || t.MinVersion == TargetVersion(r.Version)
}

// Validate creates the template twice (CheckNames) in a new project with its variables
// and runs runnel validate --strict on it, then runnel test if the template has tests.
// Secrets come from environment variables with a placeholder value. It also checks the
// secret fields of the connections.
func (r *Runnel) Validate(ctx context.Context, t *Template) []Problem {
	fail := func(format string, args ...any) []Problem {
		return []Problem{{File: t.Folder, Text: fmt.Sprintf(format, args...)}}
	}
	dir, err := os.MkdirTemp("", "runnel-template-")
	if err != nil {
		return fail("%v", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := os.WriteFile(filepath.Join(dir, "project.yaml"), t.ProjectYAML(), 0o644); err != nil {
		return fail("%v", err)
	}
	var problems []Problem
	secrets := map[string]bool{}
	for _, name := range CheckNames {
		files, err := t.Render(name)
		if err == nil {
			err = WriteRendered(dir, files)
		}
		if err != nil {
			return fail("created as %q: %v", name, err)
		}
		for _, f := range files {
			for _, m := range secretUse.FindAllStringSubmatch(string(f.Content), -1) {
				secrets[m[1]] = true
			}
			problems = append(problems, r.connectionSecrets(t, f)...)
		}
	}
	env := os.Environ()
	for _, s := range slices.Sorted(maps.Keys(secrets)) {
		env = append(env, s+"=placeholder-for-validate")
	}
	problems = append(problems, r.command(ctx, t, dir, env, "validate", "--strict", ".")...)
	if len(problems) == 0 && t.HasTests() {
		problems = append(problems, r.command(ctx, t, dir, env, "test", ".")...)
	}
	return problems
}

// command runs runnel in the project of Validate and turns a failure into problems, one
// per line of its output.
func (r *Runnel) command(ctx context.Context, t *Template, dir string, env []string, args ...string) []Problem {
	out, err := run(ctx, dir, env, r.Bin, args...)
	if err == nil {
		return nil
	}
	text := strings.TrimSpace(string(out))
	if text == "" {
		text = err.Error()
	}
	var problems []Problem
	for _, line := range strings.Split(text, "\n") {
		problems = append(problems, Problem{File: t.Folder, Text: fmt.Sprintf("runnel %s %s (created as %s): %s", r.Version, args[0], strings.Join(CheckNames, " and "), line)})
	}
	return problems
}

// connectionSecrets checks that every secret field of a connection is a reference to a
// secret, by the connection types of this version of Runnel.
func (r *Runnel) connectionSecrets(t *Template, f Rendered) []Problem {
	var doc struct {
		Kind string         `yaml:"kind"`
		Type string         `yaml:"type"`
		With map[string]any `yaml:"with"`
	}
	if err := yaml.Unmarshal(f.Content, &doc); err != nil || doc.Kind != "Connection" {
		return nil
	}
	var problems []Problem
	for _, field := range r.secretFields[doc.Type] {
		v, ok := doc.With[field]
		if !ok {
			continue
		}
		if s, _ := v.(string); !secretRef.MatchString(s) {
			problems = append(problems, Problem{File: t.Folder, Text: fmt.Sprintf("%s: with.%s of a %s connection must be a reference ${secret:NAME}", f.Path, field, doc.Type)})
		}
	}
	return problems
}

func run(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return out.Bytes(), err
}
