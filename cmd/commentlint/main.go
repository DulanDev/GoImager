package main

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type finding struct {
	Path string
	Line int
	Text string
}

var directivePrefixes = []string{
	"//go:",
	"//nolint",
	"//lint:",
	"//export ",
	"//extern ",
	"//line ",
	"//sys ",
	"// +build",
}

func isDirective(text string) bool {
	for _, p := range directivePrefixes {
		if strings.HasPrefix(text, p) {
			return true
		}
	}
	return false
}

func scanSource(path string, src []byte) ([]finding, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	if ast.IsGenerated(f) {
		return nil, nil
	}
	var out []finding
	for _, g := range f.Comments {
		for _, c := range g.List {
			if isDirective(c.Text) {
				continue
			}
			start := fset.Position(c.Pos()).Line
			for i, line := range strings.Split(c.Text, "\n") {
				out = append(out, finding{Path: path, Line: start + i, Text: strings.TrimSpace(line)})
			}
		}
	}
	return out, nil
}

func skipDir(name string) bool {
	if name == "." {
		return false
	}
	return strings.HasPrefix(name, ".") || name == "vendor" || name == "testdata" || name == "node_modules"
}

func scanTree(root string) (map[string][]finding, error) {
	out := map[string][]finding{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		items, err := scanSource(rel, src)
		if err != nil {
			return err
		}
		if len(items) > 0 {
			out[rel] = items
		}
		return nil
	})
	return out, err
}

func counts(found map[string][]finding) map[string]int {
	out := make(map[string]int, len(found))
	for p, items := range found {
		out[p] = len(items)
	}
	return out
}

func readBaseline(r io.Reader) (map[string]int, error) {
	out := map[string]int{}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("baseline line %d: want \"<path> <count>\", got %q", n, line)
		}
		c, err := strconv.Atoi(fields[1])
		if err != nil || c < 0 {
			return nil, fmt.Errorf("baseline line %d: bad count %q", n, fields[1])
		}
		out[fields[0]] = c
	}
	return out, sc.Err()
}

func writeBaseline(w io.Writer, c map[string]int) error {
	paths := make([]string, 0, len(c))
	for p, n := range c {
		if n > 0 {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	for _, p := range paths {
		if _, err := fmt.Fprintf(w, "%s %d\n", p, c[p]); err != nil {
			return err
		}
	}
	return nil
}

type drift struct {
	Path    string
	Allowed int
	Current int
}

func compare(current, baseline map[string]int) (over, under []drift) {
	seen := map[string]bool{}
	for p, n := range current {
		seen[p] = true
		if n > baseline[p] {
			over = append(over, drift{p, baseline[p], n})
		} else if n < baseline[p] {
			under = append(under, drift{p, baseline[p], n})
		}
	}
	for p, n := range baseline {
		if !seen[p] && n > 0 {
			under = append(under, drift{p, n, 0})
		}
	}
	byPath := func(d []drift) { sort.Slice(d, func(i, j int) bool { return d[i].Path < d[j].Path }) }
	byPath(over)
	byPath(under)
	return over, under
}

func loadBaseline(path string) (map[string]int, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]int{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readBaseline(f)
}

func reportOver(w io.Writer, over []drift, found map[string][]finding) {
	for _, d := range over {
		fmt.Fprintf(w, "%s: %d comment lines, baseline allows %d\n", d.Path, d.Current, d.Allowed)
		for _, f := range found[d.Path] {
			fmt.Fprintf(w, "  %s:%d: %s\n", f.Path, f.Line, f.Text)
		}
	}
	fmt.Fprintln(w, "\nComments are banned (docs/adr/0001-decisions-live-in-adrs-not-comments.md).")
	fmt.Fprintln(w, "Delete the comment, move a non-obvious decision into docs/adr/, or file an issue for a shortcut.")
}

func run(root, baselinePath string, update, list bool, stdout, stderr io.Writer) int {
	found, err := scanTree(root)
	if err != nil {
		fmt.Fprintln(stderr, "commentlint:", err)
		return 2
	}
	if list {
		paths := make([]string, 0, len(found))
		for p := range found {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		for _, p := range paths {
			for _, f := range found[p] {
				fmt.Fprintf(stdout, "%s:%d: %s\n", f.Path, f.Line, f.Text)
			}
		}
		return 0
	}
	baseline, err := loadBaseline(baselinePath)
	if err != nil {
		fmt.Fprintln(stderr, "commentlint:", err)
		return 2
	}
	current := counts(found)
	over, under := compare(current, baseline)
	if len(over) > 0 {
		reportOver(stderr, over, found)
		return 1
	}
	if update {
		var buf bytes.Buffer
		if err := writeBaseline(&buf, current); err != nil {
			fmt.Fprintln(stderr, "commentlint:", err)
			return 2
		}
		if err := os.WriteFile(baselinePath, buf.Bytes(), 0o600); err != nil {
			fmt.Fprintln(stderr, "commentlint:", err)
			return 2
		}
		total := 0
		for _, n := range current {
			total += n
		}
		fmt.Fprintf(stdout, "commentlint: baseline updated, %d comment lines in %d files\n", total, len(current))
		return 0
	}
	if len(under) > 0 {
		for _, d := range under {
			fmt.Fprintf(stderr, "%s: %d comment lines, baseline still allows %d\n", d.Path, d.Current, d.Allowed)
		}
		fmt.Fprintln(stderr, "\nComments were removed. Lock that in so they cannot come back:")
		fmt.Fprintln(stderr, "  go run ./cmd/commentlint -update")
		return 1
	}
	return 0
}

func main() {
	baseline := flag.String("baseline", ".comment-baseline", "per-file comment-line allowance")
	update := flag.Bool("update", false, "lower the baseline to the current counts; never raises it")
	list := flag.Bool("list", false, "print every comment line and exit 0")
	flag.Parse()
	root := "."
	if flag.NArg() > 0 {
		root = flag.Arg(0)
	}
	os.Exit(run(root, *baseline, *update, *list, os.Stdout, os.Stderr))
}
