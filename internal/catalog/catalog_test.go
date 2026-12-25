package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// goodFiles is a small valid template "demo" by its paths in the template folder.
func goodFiles() map[string]string {
	trigger := `kind: Trigger
apiVersion: runnel/v1
type: http
enabled: false
workflow: "{name}"
with:
  method: POST
  path: /hooks/{name}
  auth:
    hmac:
      secret: ${secret:HOOK_SECRET}
      header: X-Signature
`
	workflow := `kind: Workflow
apiVersion: runnel/v1
actions:
  - id: start
    type: core.start
  - id: log
    type: core.log
    with:
      message: "{{ request?.body?.name ?? 'none' }} at ${URL}"
links:
  - { from: start, to: log }
`
	return map[string]string{
		"template.yaml": `id: demo
name: Demo
description: A demo template.
kind: solution
minVersion: v0.1.0-alpha.17
files:
  - path: "{name}/{name}.trigger.yaml"
  - path: "{name}/{name}.workflow.yaml"
variables:
  - name: URL
    description: An address
    default: https://example.com/
`,
		"recipe.md": "# Demo\n\nIntro.\n\n## What it creates\n\n```yaml file={name}/{name}.trigger.yaml\n" + trigger +
			"```\n\n```yaml file={name}/{name}.workflow.yaml\n" + workflow +
			"```\n\n## Setup\n\nSet the secret.\n\n## Try it\n\n```bash\ncurl -X POST http://127.0.0.1:7301/hooks/{name}\n```\n",
		"files/{name}/{name}.trigger.yaml":  trigger,
		"files/{name}/{name}.workflow.yaml": workflow,
	}
}

// writeRepo writes templates (folder → files) into a new repository folder.
func writeRepo(t *testing.T, templates map[string]map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for folder, files := range templates {
		for p, content := range files {
			full := filepath.Join(root, folder, filepath.FromSlash(p))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return root
}

func loadOne(t *testing.T, files map[string]string) []Problem {
	t.Helper()
	r, err := Load(writeRepo(t, map[string]map[string]string{"demo": files}))
	if err != nil {
		t.Fatal(err)
	}
	return r.Check()
}

func TestCheckGoodTemplate(t *testing.T) {
	if problems := loadOne(t, goodFiles()); len(problems) > 0 {
		t.Fatalf("problems in a good template: %v", problems)
	}
}

func TestCheckRejects(t *testing.T) {
	tests := []struct {
		name   string
		change func(f map[string]string)
		want   string
	}{
		{"trigger switched on", func(f map[string]string) {
			replaceAll(f, "enabled: false", "enabled: true")
		}, "triggers are created switched off"},
		{"trigger without enabled", func(f map[string]string) {
			replaceAll(f, "enabled: false\n", "")
		}, "triggers are created switched off"},
		{"secret with a value", func(f map[string]string) {
			replaceAll(f, "${secret:HOOK_SECRET}", "hunter2")
		}, "with.auth.hmac.secret must be a reference ${secret:NAME}"},
		{"secret from the environment", func(f map[string]string) {
			replaceAll(f, "${secret:HOOK_SECRET}", "${env:HOOK_SECRET}")
		}, "must be a reference ${secret:NAME}"},
		{"recipe differs", func(f map[string]string) {
			f["recipe.md"] = strings.Replace(f["recipe.md"], "type: core.log", "type: core.dummy", 1)
		}, "the block for {name}/{name}.workflow.yaml differs"},
		{"file not in recipe", func(f map[string]string) {
			f["recipe.md"] = strings.Replace(f["recipe.md"], "```yaml file={name}/{name}.trigger.yaml", "```text", 1)
		}, "file {name}/{name}.trigger.yaml is not shown"},
		{"yaml block without file", func(f map[string]string) {
			f["recipe.md"] += "\n```yaml\nkey: value\n```\n"
		}, "add file=<path>"},
		{"recipe title", func(f map[string]string) {
			f["recipe.md"] = strings.Replace(f["recipe.md"], "# Demo", "# Other", 1)
		}, `the first line must be the title "# Demo"`},
		{"recipe section missing", func(f map[string]string) {
			f["recipe.md"] = strings.Replace(f["recipe.md"], "## Setup", "## Set-up", 1)
		}, `section "## Setup" is missing`},
		{"unclosed block", func(f map[string]string) {
			f["recipe.md"] += "\n```bash\necho\n"
		}, "code block is not closed"},
		{"file not listed", func(f map[string]string) {
			f["files/{name}/{name}-more.workflow.yaml"] = f["files/{name}/{name}.workflow.yaml"]
		}, "file is not listed in template.yaml"},
		{"listed file missing", func(f map[string]string) {
			delete(f, "files/{name}/{name}.trigger.yaml")
		}, "does not exist"},
		{"other file in folder", func(f map[string]string) {
			f["README.md"] = "# x\n"
		}, "only template.yaml, recipe.md and files/ belong"},
		{"id differs from folder", func(f map[string]string) {
			replaceAll(f, "id: demo", "id: other")
		}, `must be the name of the folder "demo"`},
		{"unknown field", func(f map[string]string) {
			f["template.yaml"] += "author: someone\n"
		}, "unknown field"},
		{"invalid version", func(f map[string]string) {
			replaceAll(f, "v0.1.0-alpha.17", "0.1")
		}, `minVersion "0.1"`},
		{"invalid kind", func(f map[string]string) {
			replaceAll(f, "kind: solution", "kind: project")
		}, `kind "project"`},
		{"workflow kind with two files", func(f map[string]string) {
			replaceAll(f, "kind: solution", "kind: workflow")
		}, "kind workflow creates exactly one file"},
		{"variable without default", func(f map[string]string) {
			replaceAll(f, "    default: https://example.com/\n", "")
		}, "variable URL needs a default"},
		{"variable name", func(f map[string]string) {
			replaceAll(f, "  - name: URL\n", "  - name: url\n")
		}, `variable "url"`},
		{"CRLF", func(f map[string]string) {
			f["files/{name}/{name}.workflow.yaml"] = strings.ReplaceAll(f["files/{name}/{name}.workflow.yaml"], "\n", "\r\n")
		}, "line ends must be LF"},
		{"byte order mark", func(f map[string]string) {
			f["recipe.md"] = "\uFEFF" + f["recipe.md"]
		}, "byte order mark"},
		{"no final newline", func(f map[string]string) {
			f["recipe.md"] = strings.TrimSuffix(f["recipe.md"], "\n")
		}, "must end with a newline"},
		{"ambiguous placeholder", func(f map[string]string) {
			replaceAll(f, "message: \"{{ request", "message: \"{{name}} {{ request")
		}, "{name} next to another brace"},
		{"project file", func(f map[string]string) {
			replaceAll(f, "kind: Workflow", "kind: Project")
		}, `kind "Project"`},
		{"trigger without its ending", func(f map[string]string) {
			move(f, "{name}/{name}.trigger.yaml", "{name}/{name}.yaml")
		}, "the file name of a Trigger ends with .trigger.yaml"},
		{"kind and ending differ", func(f map[string]string) {
			move(f, "{name}/{name}.trigger.yaml", "{name}/{name}.workflow.yaml")
		}, "the file name of a Trigger ends with .trigger.yaml"},
		{"invalid name", func(f map[string]string) {
			move(f, "{name}/{name}.trigger.yaml", "{name}/{name}_hook.trigger.yaml")
		}, `the name "check_hook" (from the file name) must be`},
		{"solution file outside its folder", func(f map[string]string) {
			move(f, "{name}/{name}.trigger.yaml", "triggers/{name}.trigger.yaml")
			replaceAll(f, "- path: \"triggers/{name}.trigger.yaml\"", "- path: triggers/{name}.trigger.yaml")
		}, "triggers/{name}.trigger.yaml: a solution creates its files in the folder {name}/ (scripts below scripts/)"},
		{"field name", func(f map[string]string) {
			replaceAll(f, "type: http\n", "name: \"{name}\"\ntype: http\n")
		}, "remove the field name"},
		{"file too large", func(f map[string]string) {
			f["files/{name}/{name}.workflow.yaml"] += "# " + strings.Repeat("x", MaxFileBytes) + "\n"
		}, "at most 1048576 per file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := goodFiles()
			tt.change(f)
			problems := loadOne(t, f)
			var texts []string
			for _, p := range problems {
				texts = append(texts, p.String())
			}
			if !strings.Contains(strings.Join(texts, "\n"), tt.want) {
				t.Fatalf("want a problem with %q, got:\n%s", tt.want, strings.Join(texts, "\n"))
			}
		})
	}
}

func TestCheckLimits(t *testing.T) {
	f := goodFiles()
	var list strings.Builder
	for i := range MaxFiles {
		p := "docs/{name}-" + string(rune('a'+i%26)) + strings.Repeat("x", i/26) + ".md"
		f["files/"+p] = "# doc\n"
		list.WriteString("  - path: " + p + "\n")
	}
	f["template.yaml"] = strings.Replace(f["template.yaml"], "variables:", list.String()+"variables:", 1)
	problems := loadOne(t, f)
	found := false
	for _, p := range problems {
		if strings.Contains(p.Text, "at most 50 per template") {
			found = true
		}
	}
	if !found {
		t.Fatalf("want the limit of files, got %v", problems)
	}
}

func replaceAll(f map[string]string, old, new string) {
	for k, v := range f {
		f[k] = strings.ReplaceAll(v, old, new)
	}
}

// withTest adds a test of the workflow to a template, with extra lines in its file.
func withTest(f map[string]string, extra string) {
	test := "kind: Test\napiVersion: runnel/v1\nworkflow: \"{name}\"\n" + extra + "expect:\n  status: success\n"
	f["files/{name}/{name}.test.yaml"] = test
	f["template.yaml"] = strings.Replace(f["template.yaml"], "variables:", "  - path: \"{name}/{name}.test.yaml\"\nvariables:", 1)
	f["recipe.md"] = strings.Replace(f["recipe.md"], "## Setup", "```yaml file={name}/{name}.test.yaml\n"+test+"```\n\n## Setup", 1)
}

func TestCheckTest(t *testing.T) {
	f := goodFiles()
	withTest(f, "")
	if problems := loadOne(t, f); len(problems) > 0 {
		t.Fatalf("a test is allowed, got %v", problems)
	}
	r, err := Load(writeRepo(t, map[string]map[string]string{"demo": f}))
	if err != nil {
		t.Fatal(err)
	}
	if !r.Templates[0].HasTests() {
		t.Fatal("HasTests = false for a template with a test")
	}
}

func TestCheckTestAllowExternal(t *testing.T) {
	f := goodFiles()
	withTest(f, "allowExternal: [log]\n")
	var texts []string
	for _, p := range loadOne(t, f) {
		texts = append(texts, p.String())
	}
	if !strings.Contains(strings.Join(texts, "\n"), "no allowExternal") {
		t.Fatalf("want a problem with allowExternal, got %v", texts)
	}
}

func TestCheckScriptOfSolution(t *testing.T) {
	f := goodFiles()
	script := "module.exports = { twice: (x) => 2 * x };\n"
	f["files/scripts/{name}.js"] = script
	f["template.yaml"] = strings.Replace(f["template.yaml"], "variables:", "  - path: scripts/{name}.js\nvariables:", 1)
	f["recipe.md"] = strings.Replace(f["recipe.md"], "## Setup", "```js file=scripts/{name}.js\n"+script+"```\n\n## Setup", 1)
	if problems := loadOne(t, f); len(problems) > 0 {
		t.Fatalf("a script below scripts/ is allowed, got %v", problems)
	}
}

func TestCheckSubfolderOfSolution(t *testing.T) {
	f := goodFiles()
	move(f, "{name}/{name}.trigger.yaml", "{name}/hooks/{name}-hook.trigger.yaml")
	if problems := loadOne(t, f); len(problems) > 0 {
		t.Fatalf("a subfolder of {name}/ is allowed, got %v", problems)
	}
}

func move(f map[string]string, from, to string) {
	f["files/"+to] = f["files/"+from]
	delete(f, "files/"+from)
	replaceAll(f, from, to)
}

func TestCheckPath(t *testing.T) {
	good := []string{
		"workflows/{name}.workflow.yaml",
		"triggers/{name}.yml",
		"scripts/{name}.js",
		"docs/{name}/README.md",
		"{name}-notes.md",
	}
	for _, p := range good {
		if err := CheckPath(p); err != nil {
			t.Errorf("CheckPath(%q) = %v", p, err)
		}
	}
	bad := map[string]string{
		"":                                 "empty",
		"/workflows/{name}.workflow.yaml":  "absolute",
		"C:/x/{name}.yaml":                 "drive",
		`workflows\{name}.workflow.yaml`:   "backslash",
		"../{name}.yaml":                   "..",
		"workflows/../{name}.yaml":         "..",
		"./{name}.yaml":                    ".",
		"workflows//{name}.yaml":           "empty segment",
		"workflows/.{name}.yaml":           "hidden",
		"workflows/import.workflow.yaml":   "no {name}",
		"workflows/{name}.exe":             "extension",
		"workflows/{name}.json":            "extension",
		"workflows/{name}.js":              ".js outside scripts",
		"workflows/{other}.yaml":           "other placeholder",
		"workflows/{name}}.yaml":           "stray brace",
		"workflows/{name} copy.yaml":       "space",
		"workflows/{name}.workflow.yaml:x": "stream",
	}
	for p, why := range bad {
		if err := CheckPath(p); err == nil {
			t.Errorf("CheckPath(%q) = nil, want an error (%s)", p, why)
		}
	}
}

func TestReplace(t *testing.T) {
	tests := map[string]string{
		"workflows/{name}.workflow.yaml": "workflows/orders.workflow.yaml",
		`name: "{name}"`:                 `name: "orders"`,
		"{name}-{name}":                  "orders-orders",
		"{{ name }}":                     "{{ name }}",
		"{{name}}":                       "{{name}}",
		"{name}}":                        "{name}}",
		"{timestamp}.{body}":             "{timestamp}.{body}",
		"no placeholder":                 "no placeholder",
	}
	for in, want := range tests {
		if got := Replace(in, "orders"); got != want {
			t.Errorf("Replace(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidName(t *testing.T) {
	for _, n := range []string{"orders", "a", "import-2", "second-one"} {
		if !ValidName(n) {
			t.Errorf("ValidName(%q) = false", n)
		}
	}
	for _, n := range []string{"", "Orders", "2import", "a--b", "a-", "-a", "a_b", "a b", "a/b", "../x", strings.Repeat("a", 41)} {
		if ValidName(n) {
			t.Errorf("ValidName(%q) = true", n)
		}
	}
}

func TestRender(t *testing.T) {
	r, err := Load(writeRepo(t, map[string]map[string]string{"demo": goodFiles()}))
	if err != nil {
		t.Fatal(err)
	}
	files, err := r.Templates[0].Render("orders")
	if err != nil {
		t.Fatal(err)
	}
	if files[0].Path != "orders/orders.trigger.yaml" || !strings.Contains(string(files[0].Content), "path: /hooks/orders") {
		t.Fatalf("unexpected rendering: %s\n%s", files[0].Path, files[0].Content)
	}
	if !strings.Contains(string(files[1].Content), "{{ request?.body?.name ?? 'none' }}") {
		t.Fatalf("expression changed: %s", files[1].Content)
	}
	if _, err := r.Templates[0].Render("Bad Name"); err == nil {
		t.Fatal("Render accepted an invalid name")
	}
	dir := t.TempDir()
	if err := WriteRendered(dir, files); err != nil {
		t.Fatal(err)
	}
	if err := WriteRendered(dir, files); err == nil || !strings.Contains(err.Error(), "exists already") {
		t.Fatalf("second WriteRendered = %v, want exists already", err)
	}
}

func TestProjectYAML(t *testing.T) {
	r, err := Load(writeRepo(t, map[string]map[string]string{"demo": goodFiles()}))
	if err != nil {
		t.Fatal(err)
	}
	got := string(r.Templates[0].ProjectYAML())
	want := "kind: Project\napiVersion: runnel/v1\nname: check\nsecretStore: env\nvariables:\n  URL: https://example.com/\n"
	if got != want {
		t.Fatalf("ProjectYAML =\n%s\nwant\n%s", got, want)
	}
}

func TestParseBlocks(t *testing.T) {
	md := "text\n```yaml file=a/{name}.yaml\nkey: 1\n```\n\n  ~~~~ bash\n  echo ```\n  ~~~~\n````md\n```\ninner\n```\n````\n"
	blocks, err := ParseBlocks(md)
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 3 {
		t.Fatalf("got %d blocks: %+v", len(blocks), blocks)
	}
	if b := blocks[0]; b.Lang != "yaml" || b.File != "a/{name}.yaml" || b.Content != "key: 1\n" || b.Line != 2 {
		t.Errorf("block 0: %+v", b)
	}
	if b := blocks[1]; b.Lang != "bash" || b.Content != "echo ```\n" {
		t.Errorf("block 1: %+v", b)
	}
	if b := blocks[2]; b.Content != "```\ninner\n```\n" {
		t.Errorf("block 2: %+v", b)
	}
}

func TestCompareVersions(t *testing.T) {
	ordered := []string{
		"v0.1.0-alpha.2", "v0.1.0-alpha.10", "v0.1.0-alpha.17", "v0.1.0-beta", "v0.1.0-beta.2",
		"v0.1.0-rc.1", "v0.1.0", "v0.2.0", "v0.10.0", "v1.0.0-alpha", "v1.0.0", "v1.0.1", "v1.2.0", "v10.0.0",
	}
	for i, a := range ordered {
		for j, b := range ordered {
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := CompareVersions(a, b); got != want {
				t.Errorf("CompareVersions(%s, %s) = %d, want %d", a, b, got, want)
			}
		}
	}
}

func TestTargetAndApplies(t *testing.T) {
	targets := map[string]string{
		"v1.1.0-rc.2":     "v1.1.0",
		"v1.1.0-rc.10":    "v1.1.0",
		"v1.1.0":          "v1.1.0",
		"v1.1.0-alpha.6":  "v1.1.0-alpha.6",
		"v1.1.0-beta.1":   "v1.1.0-beta.1",
		"v0.1.0-alpha.23": "v0.1.0-alpha.23",
	}
	for v, want := range targets {
		if got := TargetVersion(v); got != want {
			t.Errorf("TargetVersion(%s) = %s, want %s", v, got, want)
		}
	}
	tests := []struct {
		running, minVersion string
		applies, target     bool
	}{
		{"v1.1.0-rc.2", "v1.1.0", true, true},
		{"v1.1.0-rc.2", "v1.0.0", true, false},
		{"v1.1.0-rc.2", "v1.1.0-rc.2", true, true},
		{"v1.1.0-rc.2", "v1.1.1", false, false},
		{"v1.1.0-alpha.6", "v1.1.0", false, false},
		{"v1.0.0", "v1.1.0", false, false},
		{"v1.1.0", "v1.1.0", true, true},
	}
	for _, tt := range tests {
		r := &Runnel{Version: tt.running}
		tpl := &Template{MinVersion: tt.minVersion}
		if got := r.Applies(tpl); got != tt.applies {
			t.Errorf("Runnel %s, minVersion %s: Applies = %v, want %v", tt.running, tt.minVersion, got, tt.applies)
		}
		if got := r.IsTarget(tpl); got != tt.target {
			t.Errorf("Runnel %s, minVersion %s: IsTarget = %v, want %v", tt.running, tt.minVersion, got, tt.target)
		}
	}
}

func TestIndex(t *testing.T) {
	r, err := Load(writeRepo(t, map[string]map[string]string{"demo": goodFiles(), "a-first": renamed(goodFiles(), "a-first")}))
	if err != nil {
		t.Fatal(err)
	}
	idx := r.BuildIndex()
	if idx.Format != 1 || len(idx.Templates) != 2 || idx.Templates[0].ID != "a-first" {
		t.Fatalf("unexpected index: %+v", idx)
	}
	paths := []string{}
	for _, f := range idx.Templates[1].Files {
		paths = append(paths, f.Path)
	}
	want := "template.yaml recipe.md files/{name}/{name}.trigger.yaml files/{name}/{name}.workflow.yaml"
	if strings.Join(paths, " ") != want {
		t.Fatalf("paths = %v, want %s", paths, want)
	}
	f := idx.Templates[1].Files[0]
	if f.Size != len(goodFiles()["template.yaml"]) || len(f.SHA256) != 64 {
		t.Fatalf("file entry: %+v", f)
	}
	a, err := idx.Encode()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := r.BuildIndex().Encode()
	if string(a) != string(b) || !strings.HasSuffix(string(a), "}\n") {
		t.Fatal("index.json is not stable or lacks the final newline")
	}
	if strings.Contains(string(a), `\u003c`) || strings.Contains(string(a), `\u0026`) {
		t.Fatal("index.json escapes HTML characters")
	}
}

func renamed(f map[string]string, id string) map[string]string {
	f["template.yaml"] = strings.Replace(f["template.yaml"], "id: demo", "id: "+id, 1)
	return f
}

func TestLoadSkipsToolFolders(t *testing.T) {
	root := writeRepo(t, map[string]map[string]string{
		"demo":     goodFiles(),
		"cmd":      {"templates/main.go": "package main\n"},
		"internal": {"x.go": "package x\n"},
		".github":  {"workflows/ci.yml": "on: push\n"},
		"stray":    {"notes.md": "# x\n"},
	})
	r, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Templates) != 1 {
		t.Fatalf("templates: %d", len(r.Templates))
	}
	problems := r.Check()
	if len(problems) != 1 || problems[0].File != "stray" {
		t.Fatalf("want one problem for the folder stray, got %v", problems)
	}
}

// TestRepository checks the templates of this repository like the command check.
func TestRepository(t *testing.T) {
	r, err := Load(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range r.Check() {
		t.Error(p)
	}
	want, err := r.BuildIndex().Encode()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join("..", "..", IndexName))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Error("index.json is out of date; run: go run ./cmd/templates index")
	}
}
