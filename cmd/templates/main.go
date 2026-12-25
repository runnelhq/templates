// Command templates builds index.json and checks the templates of the catalog
// (ADR 0030 of Runnel).
//
//	go run ./cmd/templates index                  # write index.json
//	go run ./cmd/templates check                  # rules, recipes and index.json
//	go run ./cmd/templates versions               # minVersions used, one per line
//	go run ./cmd/templates validate --runnel BIN  # runnel validate for every template
//	go run ./cmd/templates probe --runnel BIN...   # first version that accepts each template
//	go run ./cmd/templates render ID DIR --name N # create a template in a project
//
// Exit codes: 0 fine, 1 problems found, 2 invalid arguments.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/runnelhq/templates/internal/catalog"
)

const usage = `usage: templates [-root DIR] <command>

commands:
  index                          write index.json from the template folders
  check                          check all templates, their recipes and index.json
  versions                       print the minVersions of the templates, one per line
  validate --runnel BIN [--exact]
                                 run "runnel validate" on every template that BIN can
                                 offer (minVersion <= its version; a release candidate
                                 counts as its release); with --exact only on those
                                 whose minVersion is its version
  probe --runnel BIN [--runnel BIN...]
                                 run "runnel validate" with every BIN on every template,
                                 whatever its minVersion, and print the first version
                                 from which on all given versions accept it
  render ID DIR --name NAME      create template ID in the project folder DIR
`

var errProblems = errors.New("problems found")

type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

func main() {
	err := run(context.Background(), os.Args[1:], os.Stdout, os.Stderr)
	var ue usageError
	switch {
	case err == nil:
	case errors.As(err, &ue):
		_, _ = fmt.Fprintf(os.Stderr, "templates: %v\n\n%s", err, usage)
		os.Exit(2)
	case errors.Is(err, errProblems):
		os.Exit(1)
	default:
		_, _ = fmt.Fprintf(os.Stderr, "templates: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("templates", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("root", ".", "folder of the repository")
	if err := fs.Parse(args); err != nil {
		return usageError{err.Error()}
	}
	if fs.NArg() == 0 {
		return usageError{"no command"}
	}
	cmd, rest := fs.Arg(0), fs.Args()[1:]
	repo, err := catalog.Load(*root)
	if err != nil {
		return err
	}
	switch cmd {
	case "index":
		return cmdIndex(repo, rest, stdout, stderr)
	case "check":
		return cmdCheck(repo, rest, stdout, stderr)
	case "versions":
		return cmdVersions(repo, rest, stdout)
	case "validate":
		return cmdValidate(ctx, repo, rest, stdout, stderr)
	case "probe":
		return cmdProbe(ctx, repo, rest, stdout)
	case "render":
		return cmdRender(repo, rest, stdout)
	}
	return usageError{fmt.Sprintf("unknown command %q", cmd)}
}

func report(w io.Writer, problems []catalog.Problem) error {
	for _, p := range problems {
		_, _ = fmt.Fprintln(w, p)
	}
	if len(problems) > 0 {
		_, _ = fmt.Fprintf(w, "%d problem(s)\n", len(problems))
		return errProblems
	}
	return nil
}

func noArgs(args []string) error {
	if len(args) > 0 {
		return usageError{fmt.Sprintf("unexpected arguments %q", args)}
	}
	return nil
}

func cmdIndex(repo *catalog.Repo, args []string, stdout, stderr io.Writer) error {
	if err := noArgs(args); err != nil {
		return err
	}
	if err := report(stderr, repo.Check()); err != nil {
		_, _ = fmt.Fprintln(stderr, "index.json was not written")
		return err
	}
	b, err := repo.BuildIndex().Encode()
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(repo.Root, catalog.IndexName), b, 0o644); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "index.json written: %d template(s), %d bytes\n", len(repo.Templates), len(b))
	return nil
}

func cmdCheck(repo *catalog.Repo, args []string, stdout, stderr io.Writer) error {
	if err := noArgs(args); err != nil {
		return err
	}
	problems := repo.Check()
	want, err := repo.BuildIndex().Encode()
	if err != nil {
		return err
	}
	got, err := os.ReadFile(filepath.Join(repo.Root, catalog.IndexName))
	switch {
	case err != nil:
		problems = append(problems, catalog.Problem{File: catalog.IndexName, Text: "cannot be read; run: go run ./cmd/templates index"})
	case !bytes.Equal(got, want):
		problems = append(problems, catalog.Problem{File: catalog.IndexName, Text: "is out of date (names, sizes or SHA-256 differ from the folders); run: go run ./cmd/templates index"})
	}
	if len(want) > catalog.MaxIndexBytes {
		problems = append(problems, catalog.Problem{File: catalog.IndexName, Text: fmt.Sprintf("%d bytes, at most %d", len(want), catalog.MaxIndexBytes)})
	}
	if err := report(stderr, problems); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "%d template(s) checked, index.json is up to date\n", len(repo.Templates))
	return nil
}

func cmdVersions(repo *catalog.Repo, args []string, stdout io.Writer) error {
	if err := noArgs(args); err != nil {
		return err
	}
	var versions []string
	for _, t := range repo.Templates {
		if !slices.Contains(versions, t.MinVersion) {
			versions = append(versions, t.MinVersion)
		}
	}
	slices.SortFunc(versions, catalog.CompareVersions)
	for _, v := range versions {
		_, _ = fmt.Fprintln(stdout, v)
	}
	return nil
}

func cmdValidate(ctx context.Context, repo *catalog.Repo, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	bin := fs.String("runnel", "", "Runnel binary")
	exact := fs.Bool("exact", false, "only templates whose minVersion is the version of the binary (a release candidate counts as its release)")
	if err := fs.Parse(args); err != nil {
		return usageError{err.Error()}
	}
	if *bin == "" || fs.NArg() > 0 {
		return usageError{"validate needs --runnel BIN and no other arguments"}
	}
	r, err := catalog.NewRunnel(ctx, *bin)
	if err != nil {
		return err
	}
	var problems []catalog.Problem
	n := 0
	for _, t := range repo.Templates {
		if !r.Applies(t) || (*exact && !r.IsTarget(t)) {
			continue
		}
		n++
		problems = append(problems, r.Validate(ctx, t)...)
	}
	if err := report(stderr, problems); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "runnel %s: %d template(s) valid\n", r.Version, n)
	return nil
}

func cmdRender(repo *catalog.Repo, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	name := fs.String("name", "", "name that replaces {name}")
	var pos []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return usageError{err.Error()}
		}
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(pos) != 2 || *name == "" {
		return usageError{"render needs ID, DIR and --name NAME"}
	}
	i := slices.IndexFunc(repo.Templates, func(t *catalog.Template) bool { return t.ID == pos[0] })
	if i < 0 {
		return fmt.Errorf("no template %q", pos[0])
	}
	t := repo.Templates[i]
	files, err := t.Render(*name)
	if err != nil {
		return err
	}
	if err := catalog.WriteRendered(pos[1], files); err != nil {
		return err
	}
	for _, f := range files {
		_, _ = fmt.Fprintf(stdout, "created %s\n", f.Path)
	}
	if len(t.Variables) > 0 {
		_, _ = fmt.Fprintln(stdout, "\nadd to project.yaml, unless they exist (variables:):")
		for _, v := range t.Variables {
			def := ""
			if v.Default != nil {
				def = *v.Default
			}
			_, _ = fmt.Fprintf(stdout, "  %s: %q  # %s\n", v.Name, def, v.Description)
		}
	}
	return nil
}

type multiFlag []string

func (m *multiFlag) String() string     { return fmt.Sprint(*m) }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

func cmdProbe(ctx context.Context, repo *catalog.Repo, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("probe", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var bins multiFlag
	fs.Var(&bins, "runnel", "Runnel binary (repeatable)")
	if err := fs.Parse(args); err != nil {
		return usageError{err.Error()}
	}
	if len(bins) == 0 || fs.NArg() > 0 {
		return usageError{"probe needs one or more --runnel BIN"}
	}
	var runnels []*catalog.Runnel
	for _, b := range bins {
		r, err := catalog.NewRunnel(ctx, b)
		if err != nil {
			return err
		}
		runnels = append(runnels, r)
	}
	slices.SortFunc(runnels, func(a, b *catalog.Runnel) int { return catalog.CompareVersions(a.Version, b.Version) })
	differ := false
	for _, t := range repo.Templates {
		first := "none"
		for i := len(runnels) - 1; i >= 0; i-- {
			if len(runnels[i].Validate(ctx, t)) > 0 {
				break
			}
			first = runnels[i].Version
		}
		mark := ""
		if first != t.MinVersion {
			mark = "  <- differs"
			differ = true
		}
		_, _ = fmt.Fprintf(stdout, "%-28s minVersion %-18s accepted from %s%s\n", t.ID, t.MinVersion, first, mark)
	}
	if differ {
		_, _ = fmt.Fprintf(stdout, "\nThe oldest version probed is %s; a template accepted by it may also work with older ones.\n", runnels[0].Version)
	}
	return nil
}
