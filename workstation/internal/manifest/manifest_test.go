package manifest

import (
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

var checkerName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func manifestErrors(fsys fs.FS) ([]string, error) {
	var problems []string
	seen := map[string]string{}
	for _, tree := range []string{"application", "task"} {
		files, err := fs.Glob(fsys, "data/"+tree+"/*/report.tsv")
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			raw, err := fs.ReadFile(fsys, file)
			if err != nil {
				return nil, err
			}
			for i, line := range strings.Split(string(raw), "\n") {
				if line == "" {
					continue
				}
				fields := strings.Split(line, "\t")
				if len(fields) != 3 {
					problems = append(problems, fmt.Sprintf("file=%s line=%d got=%q want kind, label and checker", file, i+1, line))
					continue
				}
				kind, label, checker := fields[0], fields[1], fields[2]
				if kind != "version" && kind != "config" && kind != "informational" {
					problems = append(problems, fmt.Sprintf("file=%s line=%d kind=%s want version, config or informational", file, i+1, kind))
				}
				if !checkerName.MatchString(checker) {
					problems = append(problems, fmt.Sprintf("file=%s line=%d checker=%s invalid", file, i+1, checker))
				}
				key := kind + "\t" + label
				if owner, ok := seen[key]; ok {
					problems = append(problems, fmt.Sprintf("file=%s line=%d label=%s duplicate of %s", file, i+1, label, owner))
				}
				seen[key] = file
			}
		}
	}
	if len(seen) == 0 {
		problems = append(problems, "no report rows found")
	}
	return problems, nil
}

func TestEmbeddedManifestsAreWellFormed(t *testing.T) {
	problems, err := manifestErrors(Files)
	if err != nil {
		t.Fatalf("read embedded manifests: %v", err)
	}
	if len(problems) != 0 {
		t.Errorf("problems=%v want none", problems)
	}
}

func TestManifestAcceptsVerdictBearingAndInformationalRows(t *testing.T) {
	fsys := fstest.MapFS{
		"data/task/credentials/report.tsv": &fstest.MapFile{Data: []byte("informational\tcredentials\tcredentials_guard\n")},
		"data/task/dotfiles/report.tsv":    &fstest.MapFile{Data: []byte("config\tdotfiles\tdotfiles_guard\n")},
	}
	problems, err := manifestErrors(fsys)
	if err != nil {
		t.Fatalf("read manifests: %v", err)
	}
	if len(problems) != 0 {
		t.Errorf("problems=%v want none", problems)
	}
}

func TestManifestErrorsRejectsInvalidRows(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    string
	}{
		{name: "too few columns", content: "version\talpha\n", want: "want kind, label and checker"},
		{name: "unknown kind", content: "other\talpha\talpha_version\n", want: "want version, config or informational"},
		{name: "invalid checker", content: "version\talpha\tbad-checker\n", want: "invalid"},
		{name: "duplicate label", content: "version\talpha\talpha_version\nversion\talpha\tbeta_version\n", want: "duplicate"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fsys := fstest.MapFS{
				"data/application/alpha/report.tsv": &fstest.MapFile{Data: []byte(tc.content)},
			}
			problems, err := manifestErrors(fsys)
			if err != nil {
				t.Fatalf("read manifests: %v", err)
			}
			if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, tc.want) }) {
				t.Errorf("problems=%v want one containing %q", problems, tc.want)
			}
		})
	}
}
