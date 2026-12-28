// Package catalog reads the templates of this repository, checks them against the rules
// of ADR 0030 and builds index.json.
package catalog

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"
)

// Names of the files of a template and of the index.
const (
	TemplateFile = "template.yaml"
	RecipeFile   = "recipe.md"
	FilesDir     = "files"
	IndexName    = "index.json"
)

// Kinds of templates.
const (
	KindWorkflow = "workflow"
	KindPipeline = "pipeline"
	KindSolution = "solution"
)

// Placeholder is replaced by the name the user chooses when creating a template.
const Placeholder = "{name}"

// SolutionDir is the folder a solution creates all its files in, except scripts.
const SolutionDir = Placeholder + "/"

// ScriptsDir is the folder of the project from which core.script loads modules; .js
// files of a template lie below it.
const ScriptsDir = "scripts/"

// reserved are the top-level folders of the repository that are not templates (bin
// holds the Runnel binaries for the checks and is not committed).
var reserved = []string{"bin", "cmd", "internal"}

// Template is the content of template.yaml plus what was read from its folder.
type Template struct {
	ID          string     `yaml:"id"`
	Name        string     `yaml:"name"`
	Description string     `yaml:"description"`
	Kind        string     `yaml:"kind"`
	MinVersion  string     `yaml:"minVersion"`
	Files       []File     `yaml:"files"`
	Variables   []Variable `yaml:"variables"`

	// Dir is the folder of the template, Folder its name.
	Dir    string `yaml:"-"`
	Folder string `yaml:"-"`
	// Content holds every file of the folder by its path relative to Dir (slashes),
	// e.g. "template.yaml", "recipe.md", "files/{name}/{name}.workflow.yaml".
	Content map[string][]byte `yaml:"-"`
}

// File is a file the template creates; Path is relative to the project and may
// contain {name}. Its content is files/<Path> in the template folder.
type File struct {
	Path string `yaml:"path"`
}

// Variable is a variable of project.yaml the template needs.
type Variable struct {
	Name        string  `yaml:"name"`
	Description string  `yaml:"description"`
	Default     *string `yaml:"default"`
}

// HasTests reports whether the template creates test files (.test.yaml).
func (t *Template) HasTests() bool {
	for _, f := range t.Files {
		if strings.HasSuffix(f.Path, fileKinds["Test"]) {
			return true
		}
	}
	return false
}

// Source returns the path of a file of the template relative to its folder.
func (f File) Source() string { return FilesDir + "/" + f.Path }

// Paths returns the paths of all files of the template folder, sorted: template.yaml,
// recipe.md, then the files below files/.
func (t *Template) Paths() []string {
	paths := make([]string, 0, len(t.Content))
	for p := range t.Content {
		paths = append(paths, p)
	}
	slices.SortFunc(paths, func(a, b string) int {
		if ra, rb := pathRank(a), pathRank(b); ra != rb {
			return ra - rb
		}
		return strings.Compare(a, b)
	})
	return paths
}

func pathRank(p string) int {
	switch p {
	case TemplateFile:
		return 0
	case RecipeFile:
		return 1
	}
	return 2
}

// Repo is the repository with all templates.
type Repo struct {
	Root      string
	Templates []*Template
	// Problems are found while loading (e.g. a folder without template.yaml).
	Problems []Problem
}

// Problem is a rule a file breaks.
type Problem struct {
	File string // relative to the repository, slashes
	Line int    // 0 if unknown
	Text string
}

func (p Problem) String() string {
	if p.Line > 0 {
		return fmt.Sprintf("%s:%d: error: %s", p.File, p.Line, p.Text)
	}
	return fmt.Sprintf("%s: error: %s", p.File, p.Text)
}

// Load reads all templates below root. A template is a top-level folder that is not
// hidden and not one of the folders of the tool (bin, cmd, internal).
func Load(root string) (*Repo, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	r := &Repo{Root: root}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || strings.HasPrefix(name, ".") || slices.Contains(reserved, name) {
			continue
		}
		t, problems := loadTemplate(filepath.Join(root, name), name)
		r.Problems = append(r.Problems, problems...)
		if t != nil {
			r.Templates = append(r.Templates, t)
		}
	}
	return r, nil
}

func loadTemplate(dir, folder string) (*Template, []Problem) {
	content, problems := readFolder(dir, folder)
	raw, ok := content[TemplateFile]
	if !ok {
		return nil, append(problems, Problem{File: folder, Text: "folder has no " + TemplateFile + " (every top-level folder is a template)"})
	}
	t := &Template{Dir: dir, Folder: folder, Content: content}
	if err := yaml.UnmarshalWithOptions(raw, t, yaml.DisallowUnknownField()); err != nil {
		return nil, append(problems, Problem{File: folder + "/" + TemplateFile, Text: oneLine(yaml.FormatError(err, false, false))})
	}
	return t, problems
}

// readFolder reads every regular file below dir. Symbolic links and other special
// files are reported, not followed.
func readFolder(dir, folder string) (map[string][]byte, []Problem) {
	content := map[string][]byte{}
	var problems []Problem
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			problems = append(problems, Problem{File: folder + "/" + rel, Text: "only regular files are allowed (no links)"})
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		content[rel] = b
		return nil
	})
	if err != nil {
		problems = append(problems, Problem{File: folder, Text: err.Error()})
	}
	return content, problems
}

// oneLine joins a multi-line message of the YAML parser.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// Rendered is a file of a template with {name} replaced.
type Rendered struct {
	Path    string // relative to the project, slashes
	Content []byte
}

// Render replaces {name} in the paths and the content of the template's files.
func (t *Template) Render(name string) ([]Rendered, error) {
	if !ValidName(name) {
		return nil, fmt.Errorf("invalid name %q (lowercase letters, digits and single hyphens, at most 40 characters)", name)
	}
	out := make([]Rendered, 0, len(t.Files))
	for _, f := range t.Files {
		b, ok := t.Content[f.Source()]
		if !ok {
			return nil, fmt.Errorf("%s: %s is missing", t.Folder, f.Source())
		}
		out = append(out, Rendered{Path: Replace(f.Path, name), Content: []byte(Replace(string(b), name))})
	}
	return out, nil
}

// Replace replaces every {name} that is not part of {{ … }}, i.e. not directly
// preceded by "{" or followed by "}".
func Replace(s, name string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, Placeholder)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		end := i + len(Placeholder)
		b.WriteString(s[:i])
		if ambiguousAt(s, i) {
			b.WriteString(Placeholder)
		} else {
			b.WriteString(name)
		}
		s = s[end:]
	}
}

// ambiguousAt reports whether the placeholder at i touches another brace, as in
// "{{name}}"; such text is left as it is and the check reports it.
func ambiguousAt(s string, i int) bool {
	end := i + len(Placeholder)
	return (i > 0 && s[i-1] == '{') || (end < len(s) && s[end] == '}')
}

// ValidName reports whether name may replace {name}: lowercase letters, digits and
// single hyphens, starting with a letter, at most 40 characters.
func ValidName(name string) bool {
	if name == "" || len(name) > 40 || name[0] < 'a' || name[0] > 'z' {
		return false
	}
	return validID(name)
}

// WriteRendered writes rendered files into a project folder. Nothing is written if a
// file exists already.
func WriteRendered(project string, files []Rendered) error {
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(project, filepath.FromSlash(f.Path))); err == nil {
			return fmt.Errorf("%s exists already; choose another name", f.Path)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	for _, f := range files {
		p := filepath.Join(project, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, f.Content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// ProjectYAML returns a project.yaml for checking a template with runnel validate:
// its variables with their defaults and secrets from environment variables.
func (t *Template) ProjectYAML() []byte {
	var b bytes.Buffer
	b.WriteString("kind: Project\napiVersion: runnel/v1\nname: check\nsecretStore: env\n")
	if len(t.Variables) > 0 {
		b.WriteString("variables:\n")
		for _, v := range t.Variables {
			def := ""
			if v.Default != nil {
				def = *v.Default
			}
			q, _ := yaml.Marshal(def)
			fmt.Fprintf(&b, "  %s: %s", v.Name, q)
		}
	}
	return b.Bytes()
}

// ext returns the extension of a slash path in lower case.
func ext(p string) string { return strings.ToLower(path.Ext(p)) }
