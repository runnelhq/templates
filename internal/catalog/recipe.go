package catalog

import (
	"fmt"
	"slices"
	"strings"
)

// Sections every recipe.md has, in this order (more sections may follow or lie between).
var recipeSections = []string{"## What it creates", "## Setup", "## Try it"}

// Block is a fenced code block of a recipe.
type Block struct {
	Line    int    // line of the opening fence
	Lang    string // first word of the info string
	File    string // value of file=…, "" if none
	Content string
}

// ParseBlocks returns the fenced code blocks of a Markdown text (``` or ~~~, indented
// by at most three spaces). An unclosed block is an error.
func ParseBlocks(md string) ([]Block, error) {
	lines := strings.Split(md, "\n")
	var blocks []Block
	for i := 0; i < len(lines); i++ {
		indent, fence, info, ok := openFence(lines[i])
		if !ok {
			continue
		}
		b := Block{Line: i + 1}
		fields := strings.Fields(info)
		if len(fields) > 0 {
			b.Lang = strings.ToLower(fields[0])
		}
		for _, f := range fields[1:] {
			if v, ok := strings.CutPrefix(f, "file="); ok {
				b.File = v
			}
		}
		var content strings.Builder
		closed := false
		for i++; i < len(lines); i++ {
			if isCloseFence(lines[i], fence) {
				closed = true
				break
			}
			content.WriteString(dedent(lines[i], indent))
			content.WriteByte('\n')
		}
		if !closed {
			return blocks, fmt.Errorf("line %d: code block is not closed", b.Line)
		}
		b.Content = content.String()
		blocks = append(blocks, b)
	}
	return blocks, nil
}

func openFence(line string) (indent int, fence, info string, ok bool) {
	trimmed := strings.TrimLeft(line, " ")
	indent = len(line) - len(trimmed)
	if indent > 3 || len(trimmed) < 3 || (trimmed[0] != '`' && trimmed[0] != '~') {
		return 0, "", "", false
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == trimmed[0] {
		n++
	}
	if n < 3 {
		return 0, "", "", false
	}
	info = trimmed[n:]
	if trimmed[0] == '`' && strings.Contains(info, "`") {
		return 0, "", "", false
	}
	return indent, trimmed[:n], strings.TrimSpace(info), true
}

func isCloseFence(line, fence string) bool {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 {
		return false
	}
	trimmed = strings.TrimRight(trimmed, " \t")
	return strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, fence[:1]) == ""
}

func dedent(line string, n int) string {
	for i := 0; i < n && strings.HasPrefix(line, " "); i++ {
		line = line[1:]
	}
	return line
}

// recipe checks recipe.md: the title is the name of the template, the sections are
// there, and every YAML and JavaScript file of the template is shown once, exactly as
// in files/.
func (c *checker) recipe() {
	b, ok := c.t.Content[RecipeFile]
	if !ok {
		return
	}
	md := string(b)
	lines := strings.Split(md, "\n")
	if lines[0] != "# "+c.t.Name {
		c.add(RecipeFile, 1, "the first line must be the title \"# %s\" (name in template.yaml)", c.t.Name)
	}
	last := 0
	for _, s := range recipeSections {
		i := slices.Index(lines, s)
		switch {
		case i < 0:
			c.add(RecipeFile, 0, "section %q is missing", s)
		case i < last:
			c.add(RecipeFile, i+1, "section %q must come after the sections %s", s, strings.Join(recipeSections[:slices.Index(recipeSections, s)], ", "))
		default:
			last = i
		}
	}
	blocks, err := ParseBlocks(md)
	if err != nil {
		c.add(RecipeFile, 0, "%v", err)
	}
	files := map[string]File{}
	for _, f := range c.t.Files {
		files[f.Path] = f
	}
	shown := map[string]int{}
	for _, bl := range blocks {
		if bl.File == "" {
			if slices.Contains([]string{"yaml", "yml", "js", "javascript"}, bl.Lang) {
				c.add(RecipeFile, bl.Line, "a %s block shows a file of the template: add file=<path> to its first line", bl.Lang)
			}
			continue
		}
		f, ok := files[bl.File]
		if !ok {
			c.add(RecipeFile, bl.Line, "file=%s is not a file of the template", bl.File)
			continue
		}
		if prev, seen := shown[bl.File]; seen {
			c.add(RecipeFile, bl.Line, "file %s is shown twice (first in line %d)", bl.File, prev)
			continue
		}
		shown[bl.File] = bl.Line
		if want := string(c.t.Content[f.Source()]); bl.Content != want {
			c.add(RecipeFile, bl.Line+firstDiff(bl.Content, want), "the block for %s differs from %s", bl.File, f.Source())
		}
	}
	for _, f := range c.t.Files {
		if e := ext(f.Path); (e == ".yaml" || e == ".yml" || e == ".js") && shown[f.Path] == 0 {
			c.add(RecipeFile, 0, "file %s is not shown; add a block ```%s file=%s with its content", f.Path, strings.TrimPrefix(e, "."), f.Path)
		}
	}
}

// firstDiff returns the 1-based line of the first difference of two texts.
func firstDiff(a, b string) int {
	la, lb := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range min(len(la), len(lb)) {
		if la[i] != lb[i] {
			return i + 1
		}
	}
	return min(len(la), len(lb))
}
