// Package report generates the conformance report tables and their verdict.
package report

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/manifest"
	domaintask "github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/task"
)

var errInvalidManifest = errors.New("invalid report manifest")
var checkerName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

const (
	versionsHeader    = "| Package | Version |\n|---|---|\n"
	configHeader      = "| Config | Status |\n|---|---|\n"
	informationalHead = "\n| Informational | Status |\n|---|---|\n"
	summaryHeader     = "| Area | Defined | Present | Missing | Not verifiable |\n|---|---|---|---|---|\n"
	manualStepsRow    = "| manual-steps | see docs/manual-steps.md |\n"
)

// Checkers supplies the version and guard observations for one report run.
type Checkers struct {
	Version func(context.Context, string, string) (string, error)
	Guard   func(context.Context, string, string) (string, error)
}

// Result is the aggregate line for one report area.
type Result struct {
	Area          string
	Present       int
	Total         int
	NotVerifiable int
	Informational int
	Missing       []string
}

// Line renders the result in the format the summary report reads.
func (r Result) Line() string {
	missing := strings.Join(r.Missing, ",")
	if missing == "" {
		missing = "-"
	}
	return fmt.Sprintf("%s\t%d\t%d\t%d\t%d\t%s\n",
		r.Area, r.Present, r.Total, r.NotVerifiable, r.Informational, missing)
}

// Versions writes the version table and appends its aggregate line.
func Versions(ctx context.Context, fsys fs.FS, checks Checkers, out, results io.Writer) (Result, error) {
	if _, err := io.WriteString(out, versionsHeader); err != nil {
		return Result{}, err
	}
	rows, err := manifestRows(fsys)
	if err != nil {
		return Result{}, err
	}
	area := Result{Area: "apps"}
	if err := writeVersions(ctx, rows, checks, out, &area); err != nil {
		return Result{}, err
	}
	_, err = io.WriteString(results, area.Line())
	return area, err
}

// Config writes the configuration table and appends its aggregate line.
func Config(ctx context.Context, fsys fs.FS, checks Checkers, out, results io.Writer) (Result, error) {
	if _, err := io.WriteString(out, configHeader); err != nil {
		return Result{}, err
	}
	rows, err := manifestRows(fsys)
	if err != nil {
		return Result{}, err
	}
	area := Result{Area: "config"}
	if err := writeConfigRows(ctx, rows, checks, out, &area); err != nil {
		return Result{}, err
	}
	if _, err := io.WriteString(out, informationalHead); err != nil {
		return Result{}, err
	}
	if err := writeInformationalRows(ctx, rows, checks, out, &area); err != nil {
		return Result{}, err
	}
	area.Informational++ // manual steps are informational without a guard observation.
	if _, err := io.WriteString(out, manualStepsRow); err != nil {
		return Result{}, err
	}
	_, err = io.WriteString(results, area.Line())
	return area, err
}

// Summary writes the verdict derived from aggregate result lines.
func Summary(out io.Writer, results io.Reader) error {
	if _, err := io.WriteString(out, summaryHeader); err != nil {
		return err
	}
	areas, missing, err := parseResults(results)
	if err != nil {
		return err
	}
	if len(areas) == 0 {
		_, err = io.WriteString(out, "Defined state: NOT REPORTED\n")
		return err
	}
	_, err = io.WriteString(out, verdictLine(areas, missing))
	return err
}

// Report writes the complete conformance report to out from the embedded manifests.
func Report(ctx context.Context, checks Checkers, out io.Writer) error {
	return From(ctx, manifest.Files, checks, out)
}

// From writes the complete conformance report from fsys to out.
func From(ctx context.Context, fsys fs.FS, checks Checkers, out io.Writer) error {
	var results bytes.Buffer
	if _, err := Versions(ctx, fsys, checks, out, &results); err != nil {
		return err
	}
	if _, err := Config(ctx, fsys, checks, out, &results); err != nil {
		return err
	}
	return Summary(out, &results)
}

func writeVersions(ctx context.Context, rows []manifestRow, checks Checkers, out io.Writer, area *Result) error {
	for _, row := range rows {
		if row.kind != "version" {
			continue
		}
		area.Total++
		present, err := writeVersionRow(ctx, out, row, checks)
		if err != nil {
			return err
		}
		if !present {
			area.Missing = append(area.Missing, row.label)
			continue
		}
		area.Present++
	}
	return nil
}

func writeConfigRows(ctx context.Context, rows []manifestRow, checks Checkers, out io.Writer, area *Result) error {
	for _, row := range rows {
		if row.kind != "config" {
			continue
		}
		if err := writeObservationRow(ctx, out, row, checks, area, domaintask.RoleConformance); err != nil {
			return err
		}
	}
	return nil
}

func writeInformationalRows(ctx context.Context, rows []manifestRow, checks Checkers, out io.Writer, area *Result) error {
	for _, row := range rows {
		if row.kind != "informational" {
			continue
		}
		if err := writeObservationRow(ctx, out, row, checks, area, domaintask.RoleInformational); err != nil {
			return err
		}
	}
	return nil
}

func writeVersionRow(ctx context.Context, out io.Writer, row manifestRow, checks Checkers) (bool, error) {
	value, err := checks.Version(ctx, row.capability, row.checker)
	version := firstLine(value)
	if err != nil || version == "" {
		_, writeErr := fmt.Fprintf(out, "| %s | MISSING |\n", row.label)
		return false, writeErr
	}
	_, err = fmt.Fprintf(out, "| %s | %s |\n", row.label, version)
	return true, err
}

func writeObservationRow(ctx context.Context, out io.Writer, row manifestRow, checks Checkers, area *Result, role domaintask.ConformanceRole) error {
	value, guardErr := checks.Guard(ctx, row.capability, row.checker)
	result := reportedGuardResult(value, guardErr)
	observation, err := domaintask.NewObservation(result, role)
	if err != nil {
		return err
	}
	if observation.AffectsConformance() {
		countConformanceResult(observation.Result(), row.label, area)
	} else {
		area.Informational++
	}
	_, err = fmt.Fprintf(out, "| %s | %s |\n", row.label, observation.Result())
	return err
}

func reportedGuardResult(value string, guardErr error) domaintask.GuardResult {
	result := domaintask.GuardResult(firstLine(value))
	if guardErr != nil && result == "" {
		return domaintask.GuardMissing
	}
	switch result {
	case domaintask.GuardPresent, domaintask.GuardMissing, domaintask.GuardNotVerifiable:
		return result
	default:
		return domaintask.GuardMissing
	}
}

func countConformanceResult(result domaintask.GuardResult, label string, area *Result) {
	area.Total++
	switch result {
	case domaintask.GuardPresent:
		area.Present++
	case domaintask.GuardMissing:
		area.Missing = append(area.Missing, label)
	case domaintask.GuardNotVerifiable:
		area.NotVerifiable++
	}
}

type manifestRow struct {
	capability string
	kind       string
	label      string
	checker    string
}

func manifestRows(fsys fs.FS) ([]manifestRow, error) {
	paths, err := manifestPaths(fsys)
	if err != nil {
		return nil, err
	}
	var rows []manifestRow
	seen := make(map[string]string)
	for _, file := range paths {
		fromFile, err := readManifest(fsys, file)
		if err != nil {
			return nil, err
		}
		rows, err = appendManifestRows(rows, seen, file, fromFile)
		if err != nil {
			return nil, err
		}
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%w: no report rows found", errInvalidManifest)
	}
	return rows, nil
}

func appendManifestRows(rows []manifestRow, seen map[string]string, file string, added []manifestRow) ([]manifestRow, error) {
	for _, row := range added {
		key := row.kind + "\t" + row.label
		if owner, ok := seen[key]; ok {
			return nil, fmt.Errorf("%w: file=%s label=%q duplicates %s", errInvalidManifest, file, row.label, owner)
		}
		seen[key] = file
	}
	return append(rows, added...), nil
}

func manifestPaths(fsys fs.FS) ([]string, error) {
	var paths []string
	for _, pattern := range []string{
		"data/application/*/report.tsv",
		"data/task/*/report.tsv",
	} {
		matched, err := fs.Glob(fsys, pattern)
		if err != nil {
			return nil, err
		}
		paths = append(paths, matched...)
	}
	return paths, nil
}

func readManifest(fsys fs.FS, file string) ([]manifestRow, error) {
	content, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, err
	}
	capDir := path.Dir(file)
	tree := path.Base(path.Dir(capDir))
	capability := tree + "/" + path.Base(capDir)
	scanner := bufio.NewScanner(bytes.NewReader(content))
	var rows []manifestRow
	for line := 1; scanner.Scan(); line++ {
		text := scanner.Text()
		if text == "" {
			continue
		}
		row, err := parseManifestRow(file, line, capability, text)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, scanner.Err()
}

func parseManifestRow(file string, line int, capability, text string) (manifestRow, error) {
	fields := strings.Split(text, "\t")
	if len(fields) != 3 {
		return manifestRow{}, fmt.Errorf("%w: file=%s line=%d has %d columns, want 3", errInvalidManifest, file, line, len(fields))
	}
	if fields[0] != "version" && fields[0] != "config" && fields[0] != "informational" {
		return manifestRow{}, fmt.Errorf("%w: file=%s line=%d has unknown kind %q", errInvalidManifest, file, line, fields[0])
	}
	if strings.TrimSpace(fields[1]) == "" || strings.TrimSpace(fields[2]) == "" {
		return manifestRow{}, fmt.Errorf("%w: file=%s line=%d has an empty label or checker", errInvalidManifest, file, line)
	}
	if !checkerName.MatchString(fields[2]) {
		return manifestRow{}, fmt.Errorf("%w: file=%s line=%d has invalid checker %q", errInvalidManifest, file, line, fields[2])
	}
	return manifestRow{capability: capability, kind: fields[0], label: fields[1], checker: fields[2]}, nil
}

func firstLine(value string) string {
	trimmed := strings.TrimRight(value, "\n")
	if index := strings.IndexByte(trimmed, '\n'); index >= 0 {
		return trimmed[:index]
	}
	return trimmed
}

type summaryArea struct {
	label         string
	total         int
	present       int
	notVerifiable int
	informational int
	missing       int
}

func parseResults(results io.Reader) ([]summaryArea, []string, error) {
	var areas []summaryArea
	var missing []string
	scanner := bufio.NewScanner(results)
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), "\t")
		area, labels, ok := parseResultLine(fields)
		if !ok {
			continue
		}
		areas = append(areas, area)
		if labels != "" {
			missing = append(missing, strings.Split(labels, ",")...)
		}
	}
	return areas, missing, scanner.Err()
}

func parseResultLine(fields []string) (summaryArea, string, bool) {
	if len(fields) < 6 || (fields[0] != "apps" && fields[0] != "config") {
		return summaryArea{}, "", false
	}
	numbers, ok := resultNumbers(fields)
	if !ok {
		return summaryArea{}, "", false
	}
	label := "Apps and tools"
	if fields[0] == "config" {
		label = "Configuration"
	}
	missing := numbers[1] - numbers[0] - numbers[2]
	if missing < 0 {
		missing = 0
	}
	labels := fields[5]
	if labels == "-" {
		labels = ""
	}
	return summaryArea{
		label: label, total: numbers[1], present: numbers[0],
		notVerifiable: numbers[2], informational: numbers[3], missing: missing,
	}, labels, true
}

func resultNumbers(fields []string) ([4]int, bool) {
	var numbers [4]int
	for i := range numbers {
		value, err := strconv.Atoi(fields[i+1])
		if err != nil {
			return numbers, false
		}
		numbers[i] = value
	}
	return numbers, true
}

func verdictLine(areas []summaryArea, missing []string) string {
	var out strings.Builder
	for _, area := range areas {
		writeSummaryRow(&out, area)
	}
	if len(missing) > 0 {
		fmt.Fprintf(&out, "Defined state: INCOMPLETE: %s\n", strings.Join(missing, ", "))
		return out.String()
	}
	present, defined, notVerifiable, informational := 0, 0, 0, 0
	for _, area := range areas {
		present += area.present
		defined += area.total
		notVerifiable += area.notVerifiable
		informational += area.informational
	}
	fmt.Fprintf(&out, "Defined state: PRESENT (%d/%d automated checks; %d not verifiable; %d informational)\n",
		present, defined, notVerifiable, informational)
	return out.String()
}

func writeSummaryRow(out *strings.Builder, area summaryArea) {
	fmt.Fprintf(out, "| %s | %d | %d | %d | %d |\n",
		area.label, area.total, area.present, area.missing, area.notVerifiable)
}
