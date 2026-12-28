package catalog

import (
	"bytes"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/goccy/go-yaml"
)

// Limits of ADR 0030 (section 3 and "Sicherheit").
const (
	MaxFiles         = 50      // files per template, template.yaml and recipe.md included
	MaxTemplateBytes = 4 << 20 // all files of a template
	MaxFileBytes     = 1 << 20 // one file
	MaxIndexBytes    = 256 << 10
	MaxTemplates     = 200
	maxNameLen       = 60
	maxDescLen       = 300
	maxIDLen         = 40
)

var (
	idPattern       = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	versionPattern  = regexp.MustCompile(`^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z.-]+)?$`)
	segmentPattern  = regexp.MustCompile(`^[A-Za-z0-9_{}-][A-Za-z0-9._{}-]*$`)
	variablePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	secretRef       = regexp.MustCompile(`^\$\{secret:[A-Za-z0-9_.-]+\}$`)
)

// secretKeys are fields that hold credentials wherever they appear in a file; their
// value must be a reference ${secret:NAME}.
var secretKeys = []string{"password", "secret", "token", "apikey", "clientsecret", "passphrase", "privatekey"}

// fileKinds are the kinds a template may create, with the ending of their file name:
// Runnel finds building blocks by the ending and takes their name from the file name
// (ADR 0032 of Runnel); the folder is free.
var fileKinds = map[string]string{
	"Workflow":    ".workflow.yaml",
	"Pipeline":    ".pipeline.yaml",
	"Trigger":     ".trigger.yaml",
	"Connection":  ".connection.yaml",
	"Environment": ".environment.yaml",
	"Test":        ".test.yaml",
}

// blockName is the pattern of the name of a building block, taken from its file name.
var blockName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

func validID(s string) bool { return idPattern.MatchString(s) }

// Check checks all templates of the repository and returns the problems found.
func (r *Repo) Check() []Problem {
	problems := slices.Clone(r.Problems)
	if len(r.Templates) > MaxTemplates {
		problems = append(problems, Problem{File: IndexName, Text: fmt.Sprintf("%d templates, at most %d", len(r.Templates), MaxTemplates)})
	}
	for _, t := range r.Templates {
		problems = append(problems, t.Check()...)
	}
	return problems
}

// Check checks one template: template.yaml, the files and their paths, the limits and
// recipe.md.
func (t *Template) Check() []Problem {
	c := &checker{t: t}
	c.metadata()
	c.folder()
	c.limits()
	for _, f := range t.Files {
		c.file(f)
	}
	c.kind()
	c.recipe()
	return c.problems
}

type checker struct {
	t        *Template
	problems []Problem
}

func (c *checker) add(file string, line int, format string, args ...any) {
	c.problems = append(c.problems, Problem{File: c.t.Folder + "/" + file, Line: line, Text: fmt.Sprintf(format, args...)})
}

func (c *checker) metadata() {
	t := c.t
	const f = TemplateFile
	switch {
	case t.ID == "":
		c.add(f, 0, "id is missing")
	case t.ID != t.Folder:
		c.add(f, 0, "id %q must be the name of the folder %q", t.ID, t.Folder)
	case !validID(t.ID) || len(t.ID) > maxIDLen:
		c.add(f, 0, "id %q: lowercase letters, digits and single hyphens, at most %d characters", t.ID, maxIDLen)
	}
	if t.Name == "" || len(t.Name) > maxNameLen || strings.ContainsAny(t.Name, "\r\n") {
		c.add(f, 0, "name is required, one line, at most %d characters", maxNameLen)
	}
	if t.Description == "" || len(t.Description) > maxDescLen || strings.ContainsAny(t.Description, "\r\n") {
		c.add(f, 0, "description is required, one line, at most %d characters", maxDescLen)
	}
	if !slices.Contains([]string{KindWorkflow, KindPipeline, KindSolution}, t.Kind) {
		c.add(f, 0, "kind %q: one of workflow, pipeline, solution", t.Kind)
	}
	if !versionPattern.MatchString(t.MinVersion) {
		c.add(f, 0, "minVersion %q: a version of Runnel like v1.0.0 or v0.1.0-alpha.17", t.MinVersion)
	}
	if len(t.Files) == 0 {
		c.add(f, 0, "files is empty")
	}
	seen := map[string]bool{}
	for _, v := range t.Variables {
		switch {
		case !variablePattern.MatchString(v.Name):
			c.add(f, 0, "variable %q: upper case letters, digits and _", v.Name)
		case seen[v.Name]:
			c.add(f, 0, "variable %s is listed twice", v.Name)
		}
		seen[v.Name] = true
		if v.Description == "" {
			c.add(f, 0, "variable %s needs a description", v.Name)
		}
		if v.Default == nil {
			c.add(f, 0, "variable %s needs a default (may be \"\")", v.Name)
		}
	}
}

// folder checks that the folder holds template.yaml, recipe.md and exactly the files
// listed in template.yaml below files/.
func (c *checker) folder() {
	listed := map[string]bool{}
	targets := map[string]string{}
	for _, f := range c.t.Files {
		if listed[f.Source()] {
			c.add(TemplateFile, 0, "file %s is listed twice", f.Path)
		}
		listed[f.Source()] = true
		key := strings.ToLower(f.Path)
		if other, ok := targets[key]; ok && other != f.Path {
			c.add(TemplateFile, 0, "files %s and %s differ only in case (Windows)", other, f.Path)
		}
		targets[key] = f.Path
		if _, ok := c.t.Content[f.Source()]; !ok {
			c.add(TemplateFile, 0, "file %s is listed, but %s does not exist", f.Path, f.Source())
		}
	}
	if _, ok := c.t.Content[RecipeFile]; !ok {
		c.add(RecipeFile, 0, "%s is missing", RecipeFile)
	}
	for _, p := range slices.Sorted(maps.Keys(c.t.Content)) {
		if p == TemplateFile || p == RecipeFile {
			continue
		}
		if !strings.HasPrefix(p, FilesDir+"/") {
			c.add(p, 0, "only %s, %s and %s/ belong in a template folder", TemplateFile, RecipeFile, FilesDir)
			continue
		}
		if !listed[p] {
			c.add(p, 0, "file is not listed in %s", TemplateFile)
		}
	}
	for _, p := range slices.Sorted(maps.Keys(c.t.Content)) {
		c.text(p, c.t.Content[p])
	}
}

// text checks that a file is UTF-8 without byte order mark, with LF line ends and a
// final newline.
func (c *checker) text(p string, b []byte) {
	switch {
	case !utf8.Valid(b):
		c.add(p, 0, "not valid UTF-8")
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		c.add(p, 0, "starts with a byte order mark")
	case bytes.IndexByte(b, 0) >= 0:
		c.add(p, 0, "contains a NUL byte")
	case bytes.IndexByte(b, '\r') >= 0:
		c.add(p, 0, "contains CR; line ends must be LF")
	case len(b) == 0 || b[len(b)-1] != '\n':
		c.add(p, 0, "must end with a newline")
	}
}

func (c *checker) limits() {
	total := 0
	for _, p := range slices.Sorted(maps.Keys(c.t.Content)) {
		n := len(c.t.Content[p])
		total += n
		if n > MaxFileBytes {
			c.add(p, 0, "%d bytes, at most %d per file", n, MaxFileBytes)
		}
	}
	if len(c.t.Content) > MaxFiles {
		c.add(TemplateFile, 0, "%d files, at most %d per template (template.yaml and recipe.md included)", len(c.t.Content), MaxFiles)
	}
	if total > MaxTemplateBytes {
		c.add(TemplateFile, 0, "%d bytes in all, at most %d per template", total, MaxTemplateBytes)
	}
}

// CheckPath checks a path of a file a template creates: relative to the project, with
// slashes, no "..", no drive, an allowed extension, and {name} in it.
func CheckPath(p string) error {
	if p == "" {
		return fmt.Errorf("path is empty")
	}
	if strings.HasPrefix(p, "/") || strings.Contains(p, `\`) || strings.Contains(p, ":") {
		return fmt.Errorf("path %q: relative with slashes, no drive or absolute path", p)
	}
	for seg := range strings.SplitSeq(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("path %q: no empty, . or .. segments", p)
		}
		if !segmentPattern.MatchString(seg) {
			return fmt.Errorf("path %q: letters, digits, . _ - and {name} only; no hidden files", p)
		}
		if strings.Contains(strings.ReplaceAll(seg, Placeholder, ""), "{") || strings.Contains(strings.ReplaceAll(seg, Placeholder, ""), "}") {
			return fmt.Errorf("path %q: braces only as {name}", p)
		}
	}
	if !strings.Contains(p, Placeholder) {
		return fmt.Errorf("path %q must contain {name}, so the template can be created more than once", p)
	}
	switch ext(p) {
	case ".yaml", ".yml", ".md":
	case ".js":
		if !strings.HasPrefix(p, ScriptsDir) {
			return fmt.Errorf("path %q: .js files only below scripts/", p)
		}
	default:
		return fmt.Errorf("path %q: allowed are .yaml, .yml, .md and .js (below scripts/)", p)
	}
	return nil
}

func (c *checker) file(f File) {
	if err := CheckPath(f.Path); err != nil {
		c.add(TemplateFile, 0, "%v", err)
		return
	}
	b, ok := c.t.Content[f.Source()]
	if !ok {
		return
	}
	for _, line := range ambiguousLines(b) {
		c.add(f.Source(), line, "{name} next to another brace is ambiguous with {{ … }}; write {{ name }} with spaces")
	}
	if e := ext(f.Path); e == ".yaml" || e == ".yml" {
		c.yamlFile(f, b)
	}
}

// ambiguousLines returns the lines where {name} touches another brace.
func ambiguousLines(b []byte) []int {
	var lines []int
	for i, line := range strings.Split(string(b), "\n") {
		for j := 0; ; {
			k := strings.Index(line[j:], Placeholder)
			if k < 0 {
				break
			}
			if ambiguousAt(line, j+k) {
				lines = append(lines, i+1)
				break
			}
			j += k + len(Placeholder)
		}
	}
	return lines
}

// yamlFile checks the kind of a YAML file against its file name, that it has no field
// name, that triggers are off and that credentials are only references to secrets.
func (c *checker) yamlFile(f File, b []byte) {
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(Replace(string(b), "check")), &doc); err != nil {
		c.add(f.Source(), 0, "invalid YAML: %s", oneLine(yaml.FormatError(err, false, false)))
		return
	}
	kind, _ := doc["kind"].(string)
	suffix, ok := fileKinds[kind]
	if !ok {
		c.add(f.Source(), 0, "kind %q: a template creates Workflow, Pipeline, Trigger, Connection, Environment or Test files (not Project or Plugin)", kind)
		return
	}
	base := path.Base(Replace(f.Path, "check"))
	if !strings.HasSuffix(base, suffix) {
		c.add(f.Source(), 0, "the file name of a %s ends with %s (Runnel finds building blocks by the ending)", kind, suffix)
	} else if n := strings.TrimSuffix(base, suffix); !blockName.MatchString(n) {
		c.add(f.Source(), 0, "the name %q (from the file name) must be lowercase letters, digits and -, starting with a letter", n)
	}
	if _, ok := doc["name"]; ok {
		c.add(f.Source(), 0, "remove the field name: the name comes from the file name")
	}
	if _, ok := doc["allowExternal"]; ok && kind == "Test" {
		c.add(f.Source(), 0, "a test of a template mocks every step that acts outside (no allowExternal)")
	}
	if kind == "Trigger" {
		if enabled, ok := doc["enabled"].(bool); !ok || enabled {
			c.add(f.Source(), 0, "triggers are created switched off: enabled: false")
		}
	}
	walkSecrets(doc, "", func(key, at string, value any) {
		s, _ := value.(string)
		if !secretRef.MatchString(s) {
			c.add(f.Source(), 0, "%s must be a reference ${secret:NAME}, never a value", at)
		}
	})
}

// walkSecrets calls fn for every field named like a credential (see secretKeys).
func walkSecrets(v any, at string, fn func(key, at string, value any)) {
	switch v := v.(type) {
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(v)) {
			p := k
			if at != "" {
				p = at + "." + k
			}
			if slices.Contains(secretKeys, strings.ToLower(k)) {
				if _, nested := v[k].(map[string]any); !nested {
					fn(k, p, v[k])
					continue
				}
			}
			walkSecrets(v[k], p, fn)
		}
	case []any:
		for i, e := range v {
			walkSecrets(e, fmt.Sprintf("%s[%d]", at, i), fn)
		}
	}
}

// kind checks that a workflow or pipeline template creates exactly that one file.
func (c *checker) kind() {
	files := c.t.Files
	switch c.t.Kind {
	case KindWorkflow, KindPipeline:
		suffix := "." + c.t.Kind + ".yaml"
		if len(files) != 1 || !strings.HasSuffix(files[0].Path, suffix) {
			c.add(TemplateFile, 0, "kind %s creates exactly one file *%s; use kind solution for more", c.t.Kind, suffix)
		}
	case KindSolution:
		if len(files) < 2 {
			c.add(TemplateFile, 0, "kind solution creates two or more files; use workflow or pipeline for one")
		}
		// All files of a solution lie in one folder, so that it can be found, moved
		// and removed as a whole; only scripts must be below scripts/ (ADR 0028 of Runnel).
		for _, f := range files {
			if !strings.HasPrefix(f.Path, SolutionDir) && !strings.HasPrefix(f.Path, ScriptsDir) {
				c.add(TemplateFile, 0, "%s: a solution creates its files in the folder %s (scripts below %s)", f.Path, SolutionDir, ScriptsDir)
			}
		}
	}
}
