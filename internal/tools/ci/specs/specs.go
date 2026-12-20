package specs

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

const (
	maxSpecLines = 250
	maxSpecIDLen = 40
)

var (
	specIDRe       = regexp.MustCompile(`\[([A-Z][A-Z0-9]+(?:-[A-Z0-9]+)+|[a-z][a-z0-9]*(?:\.[a-z0-9]+)+)\]`)
	ticketEPNameRe = regexp.MustCompile(`^[a-z][a-z0-9]{1,9}-[0-9]+-[a-z0-9]+(?:-[a-z0-9]+)*\.md$`)
	dateEPNameRe   = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}-[a-z0-9]+(?:-[a-z0-9]+)*\.md$`)
	archiveLinkRe  = regexp.MustCompile(`\]\([^)]*eps/archive/[^)]*\)`)
)

// Diagnostic describes a single spec or EP lifecycle violation.
type Diagnostic struct {
	Code    string `json:"code"`
	Subject string `json:"subject"`
	Message string `json:"message"`
	FixHint string `json:"fix_hint,omitempty"`
}

// CheckReport is the result of `specs check`.
type CheckReport struct {
	OK          bool         `json:"ok"`
	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`
}

// SpecMapReport summarizes living specs, linked test files, and active EPs.
type SpecMapReport struct {
	Specs     []SpecDocSummary `json:"specs"`
	ActiveEPs []EPSummary      `json:"active_eps"`
}

// SpecDocSummary describes a single living specification file in docs/specs/.
type SpecDocSummary struct {
	Path         string              `json:"path"`
	Lines        int                 `json:"lines"`
	Requirements map[string][]string `json:"requirements"`
}

// EPSummary describes an active Enhancement Proposal in docs/eps/.
type EPSummary struct {
	Path       string   `json:"path"`
	ID         string   `json:"id"`
	Status     string   `json:"status"`
	TargetSpec string   `json:"target_spec"`
	ReqIDs     []string `json:"req_ids"`
}

type epFrontmatter struct {
	ID         string `yaml:"id"`
	Status     string `yaml:"status"`
	TargetSpec string `yaml:"target_spec"`
}

type parsedSpecDoc struct {
	rel     string
	lines   int
	content string
	reqs    map[string]bool
}

type parsedEPDoc struct {
	rel       string
	inArchive bool
	fm        epFrontmatter
	hasFM     bool
	reqIDs    []string
}

// NewCmd constructs the `ci specs` command group (`map`, `check`).
func NewCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "specs",
		Short: "Query and verify living specs, EP lifecycle, and // +ci:spec test links",
	}
	cmd.AddCommand(newMapCmd(), newCheckCmd())
	return cmd
}

func newMapCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "map",
		Short: "Show living specs, linked test files, and active EPs",
		RunE: func(cmd *cobra.Command, _ []string) error {
			report, err := BuildSpecMap(shared.FindModuleRoot())
			if err != nil {
				return err
			}
			if asJSON {
				data, err := json.MarshalIndent(report, "", "  ")
				if err != nil {
					return err
				}
				fmt.Println(string(data))
				return nil
			}
			printSpecMapHuman(report)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Emit machine-readable JSON")
	return cmd
}

func newCheckCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "Verify living spec sizes, EP lifecycle/archive isolation, and // +ci:spec test links",
		RunE: func(cmd *cobra.Command, _ []string) error {
			rep := Check(shared.FindModuleRoot())
			if rep.OK {
				fmt.Println("  [OK] Living specs, EP lifecycle, and +ci:spec test links verified.")
				return nil
			}
			fmt.Print(FormatReport(rep))
			return fmt.Errorf("%d spec/EP diagnostic(s) failed", len(rep.Diagnostics))
		},
	}
}

// FormatReport renders a human-readable summary of failed spec/EP diagnostics.
func FormatReport(rep *CheckReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Spec/EP verification failed (%d diagnostics):\n", len(rep.Diagnostics))
	for i, d := range rep.Diagnostics {
		fmt.Fprintf(&b, "  [%d] %s [%s]: %s\n", i+1, d.Code, d.Subject, d.Message)
		if d.FixHint != "" {
			fmt.Fprintf(&b, "      fix: %s\n", d.FixHint)
		}
	}
	return b.String()
}

// BuildSpecMap builds a structured summary of living specs, linked test files, and active EPs.
func BuildSpecMap(root string) (*SpecMapReport, error) {
	specs, err := loadSpecDocs(root)
	if err != nil {
		return nil, err
	}
	eps, err := loadEPDocs(root)
	if err != nil {
		return nil, err
	}
	testRefs, err := collectTestSpecRefs(root)
	if err != nil {
		return nil, err
	}

	rep := &SpecMapReport{}
	for _, s := range specs {
		sum := SpecDocSummary{
			Path:         s.rel,
			Lines:        s.lines,
			Requirements: make(map[string][]string, len(s.reqs)),
		}
		for id := range s.reqs {
			sum.Requirements[id] = testRefs[id]
		}
		rep.Specs = append(rep.Specs, sum)
	}
	for _, ep := range eps {
		if ep.inArchive {
			continue
		}
		rep.ActiveEPs = append(rep.ActiveEPs, EPSummary{
			Path:       ep.rel,
			ID:         ep.fm.ID,
			Status:     ep.fm.Status,
			TargetSpec: ep.fm.TargetSpec,
			ReqIDs:     ep.reqIDs,
		})
	}
	return rep, nil
}

// Check verifies living specs, EP lifecycle rules, and // +ci:spec test links under root.
func Check(root string) *CheckReport {
	rep := &CheckReport{OK: true}
	add := func(code, subject, msg, hint string) {
		rep.OK = false
		rep.Diagnostics = append(rep.Diagnostics, Diagnostic{
			Code:    code,
			Subject: subject,
			Message: msg,
			FixHint: hint,
		})
	}

	specs, err := loadSpecDocs(root)
	if err != nil {
		add("SPEC_READ", "docs/specs", fmt.Sprintf("cannot read docs/specs: %v", err), "Ensure docs/specs is readable.")
		return rep
	}
	eps, err := loadEPDocs(root)
	if err != nil {
		add("EP_READ", "docs/eps", fmt.Sprintf("cannot read docs/eps: %v", err), "Ensure docs/eps is readable.")
		return rep
	}
	testRefs, err := collectTestSpecRefs(root)
	if err != nil {
		add("SPEC_REF_READ", ".", fmt.Sprintf("cannot scan test files for +ci:spec: %v", err), "Ensure test files are readable.")
		return rep
	}

	specReqs := make(map[string]bool)
	specReqOwner := make(map[string]string)
	for _, s := range specs {
		ignoreSize := checkSpecIgnores(s.rel, s.content, add)
		if !ignoreSize && s.lines > maxSpecLines {
			add("SPEC_SIZE", s.rel,
				fmt.Sprintf("living spec %s has %d lines (max %d)", s.rel, s.lines, maxSpecLines),
				"Condense or split the living spec instead of appending indefinitely (max 250 lines).")
		}
		if archiveLinkRe.MatchString(s.content) {
			add("ARCHIVE_LINK", s.rel,
				fmt.Sprintf("living spec %s links into docs/eps/archive/", s.rel),
				"Remove archive links from living specs so historical EPs stay quarantined.")
		}
		for id, planned := range s.reqs {
			if len(id) > maxSpecIDLen {
				add("SPEC_ID_TOO_LONG", id,
					fmt.Sprintf("requirement [%s] in %s is %d chars (max %d)", id, s.rel, len(id), maxSpecIDLen),
					fmt.Sprintf("Shorten the requirement slug to at most %d characters.", maxSpecIDLen))
			}
			if prev, exists := specReqOwner[id]; exists {
				add("DUPLICATE_SPEC_ID", id,
					fmt.Sprintf("requirement [%s] is defined in multiple living specs (%s and %s)", id, prev, s.rel),
					"Use globally unique requirement IDs across all docs/specs/*.md files.")
				continue
			}
			specReqOwner[id] = s.rel
			specReqs[id] = planned
		}
	}

	activeEPReqs := checkEPDocs(root, eps, specReqs, add)

	for id, files := range testRefs {
		if _, inSpec := specReqs[id]; !inSpec && !activeEPReqs[id] {
			add("SPEC_REF_BROKEN", files[0],
				fmt.Sprintf("test %s references unknown spec ID %q", files[0], id),
				fmt.Sprintf("Define [%s] in docs/specs/*.md or an active EP in docs/eps/, or remove `// +ci:spec %s`.", id, id))
		}
	}
	for id, planned := range specReqs {
		if !planned && len(testRefs[id]) == 0 {
			add("SPEC_UNTESTED", id,
				fmt.Sprintf("active requirement [%s] in docs/specs/ has no linked `// +ci:spec %s` test", id, id),
				fmt.Sprintf("Add `// +ci:spec %s` above a test verifying it, or mark it `(planned)`.", id))
		}
	}
	return rep
}

func checkSpecIgnores(rel, content string, add func(code, subject, msg, hint string)) bool {
	ignoreSize := false
	for line := range strings.SplitSeq(content, "\n") {
		after, ok := strings.CutPrefix(strings.TrimSpace(line), "<!-- +ci:ignore")
		if !ok {
			continue
		}
		body := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(after), "-->"))
		codePart, reasonPart, hasReason := strings.Cut(body, "//")
		code := strings.TrimSpace(codePart)
		reason := strings.TrimSpace(reasonPart)
		if code != "SPEC_SIZE" {
			add("INVALID_IGNORE", rel,
				fmt.Sprintf("spec rule %q cannot be suppressed with +ci:ignore", code),
				"Only SPEC_SIZE may be suppressed with `<!-- +ci:ignore SPEC_SIZE // <reason> -->`.")
			continue
		}
		if !hasReason || reason == "" {
			add("INVALID_IGNORE", rel,
				"+ci:ignore SPEC_SIZE requires a '// <reason>' justification",
				"Use `<!-- +ci:ignore SPEC_SIZE // <reason> -->`.")
			continue
		}
		ignoreSize = true
	}
	return ignoreSize
}

func isValidEPFilename(name string, inArchive bool) bool {
	if dateEPNameRe.MatchString(name) {
		return true
	}
	if ticketEPNameRe.MatchString(name) {
		if !inArchive && strings.HasPrefix(name, "ep-") {
			return false
		}
		return true
	}
	return false
}

func checkEPDocs(root string, eps []parsedEPDoc, specReqs map[string]bool, add func(code, subject, msg, hint string)) map[string]bool {
	activeEPReqs := make(map[string]bool)
	activeEPReqOwner := make(map[string]string)
	for _, ep := range eps {
		if !isValidEPFilename(filepath.Base(ep.rel), ep.inArchive) {
			add("EP_FILENAME", ep.rel,
				fmt.Sprintf("EP filename %q does not match collision-free naming (<prefix>-<number>-<slug>.md or YYYY-MM-DD-<slug>.md)", filepath.Base(ep.rel)),
				"Rename to <prefix>-<number>-<slug>.md (e.g. gh-2-history-limit.md, eng-142-history-limit.md) or YYYY-MM-DD-<slug>.md (e.g. 2026-12-10-history-limit.md).")
		}
		if !ep.hasFM || ep.fm.ID == "" {
			add("EP_LIFECYCLE", ep.rel, fmt.Sprintf("EP %s is missing YAML frontmatter (id, status, target_spec)", ep.rel), "Add leading `---` YAML frontmatter with id, status, and target_spec.")
			continue
		}
		switch ep.fm.Status {
		case "draft", "active":
			if ep.inArchive {
				add("EP_LIFECYCLE", ep.rel, fmt.Sprintf("EP %s with status %q must not live in docs/eps/archive/", ep.rel, ep.fm.Status), "Move active/draft EPs to docs/eps/ or mark them folded/rejected.")
			}
		case "folded", "rejected":
			if !ep.inArchive {
				add("EP_LIFECYCLE", ep.rel, fmt.Sprintf("EP %s with status %q must be archived in docs/eps/archive/", ep.rel, ep.fm.Status), "Move folded or rejected EPs into docs/eps/archive/.")
			}
		default:
			add("EP_LIFECYCLE", ep.rel, fmt.Sprintf("EP %s has invalid status %q", ep.rel, ep.fm.Status), "Use one of: draft, active, folded, rejected.")
		}

		if ep.fm.Status == "active" {
			target := filepath.ToSlash(strings.TrimSpace(ep.fm.TargetSpec))
			if target == "" {
				add("EP_LIFECYCLE", ep.rel, fmt.Sprintf("active EP %s must specify target_spec", ep.rel), "Set target_spec to a living spec path under docs/specs/.")
			} else if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(target))); err != nil {
				add("EP_LIFECYCLE", ep.rel, fmt.Sprintf("active EP %s references missing target_spec %q", ep.rel, target), fmt.Sprintf("Create %s or fix target_spec in %s.", target, ep.rel))
			}
			for _, id := range ep.reqIDs {
				if len(id) > maxSpecIDLen {
					add("SPEC_ID_TOO_LONG", id,
						fmt.Sprintf("requirement [%s] in %s is %d chars (max %d)", id, ep.rel, len(id), maxSpecIDLen),
						fmt.Sprintf("Shorten the requirement slug to at most %d characters.", maxSpecIDLen))
				}
				if _, exists := specReqs[id]; exists {
					add("DUPLICATE_SPEC_ID", id,
						fmt.Sprintf("requirement [%s] exists in both active EP %s and docs/specs/", id, ep.rel),
						fmt.Sprintf("Finish folding %s into docs/specs/ and archive it with status: folded.", ep.rel))
				}
				if prev, exists := activeEPReqOwner[id]; exists {
					add("DUPLICATE_SPEC_ID", id,
						fmt.Sprintf("requirement [%s] is defined in multiple active EPs (%s and %s)", id, prev, ep.rel),
						"Use globally unique requirement IDs across active EPs.")
				}
				activeEPReqOwner[id] = ep.rel
				activeEPReqs[id] = true
			}
		}
	}
	return activeEPReqs
}

func loadSpecDocs(root string) ([]parsedSpecDoc, error) {
	dir := filepath.Join(root, "docs", "specs")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil, nil
	}
	var docs []parsedSpecDoc
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".md") {
			return walkErr
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		content := string(data)
		docs = append(docs, parsedSpecDoc{
			rel:     filepath.ToSlash(rel),
			lines:   countLines(content),
			content: content,
			reqs:    extractSpecReqs(content),
		})
		return nil
	})
	sort.Slice(docs, func(i, j int) bool { return docs[i].rel < docs[j].rel })
	return docs, err
}

func loadEPDocs(root string) ([]parsedEPDoc, error) {
	dir := filepath.Join(root, "docs", "eps")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil, nil
	}
	var docs []parsedEPDoc
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".md") {
			return walkErr
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		content := string(data)
		fm, hasFM := parseEPFrontmatter(content)
		var reqIDs []string
		for id := range extractSpecReqs(content) {
			reqIDs = append(reqIDs, id)
		}
		sort.Strings(reqIDs)
		docs = append(docs, parsedEPDoc{
			rel:       relSlash,
			inArchive: strings.HasPrefix(relSlash, "docs/eps/archive/"),
			fm:        fm,
			hasFM:     hasFM,
			reqIDs:    reqIDs,
		})
		return nil
	})
	sort.Slice(docs, func(i, j int) bool { return docs[i].rel < docs[j].rel })
	return docs, err
}

func collectTestSpecRefs(root string) (map[string][]string, error) {
	refs := make(map[string][]string)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "vendor" || name == "dist") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), "_test.go") || d.Name() == "mockery_mocks_test.go" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		for line := range strings.SplitSeq(string(data), "\n") {
			after, ok := strings.CutPrefix(strings.TrimSpace(line), "// +ci:spec ")
			if !ok {
				continue
			}
			for id := range strings.FieldsSeq(after) {
				refs[id] = append(refs[id], relSlash)
			}
		}
		return nil
	})
	for id := range refs {
		sort.Strings(refs[id])
	}
	return refs, err
}

func extractSpecReqs(content string) map[string]bool {
	reqs := make(map[string]bool)
	for line := range strings.SplitSeq(content, "\n") {
		matches := specIDRe.FindAllStringSubmatchIndex(line, -1)
		if len(matches) == 0 {
			continue
		}
		planned := strings.Contains(strings.ToLower(line), "(planned)")
		for _, m := range matches {
			if m[1] < len(line) && line[m[1]] == '(' {
				continue
			}
			reqs[line[m[2]:m[3]]] = planned
		}
	}
	return reqs
}

func parseEPFrontmatter(content string) (epFrontmatter, bool) {
	norm := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return epFrontmatter{}, false
	}
	end := strings.Index(norm[4:], "\n---")
	if end < 0 {
		return epFrontmatter{}, false
	}
	var fm epFrontmatter
	if err := yaml.Unmarshal([]byte(norm[4:4+end]), &fm); err != nil {
		return epFrontmatter{}, false
	}
	return fm, true
}

func countLines(content string) int {
	lines := strings.Count(content, "\n")
	if len(content) > 0 && content[len(content)-1] != '\n' {
		lines++
	}
	return lines
}

func printSpecMapHuman(r *SpecMapReport) {
	if len(r.Specs) == 0 {
		fmt.Println("Living Specs: (none)")
	} else {
		fmt.Println("Living Specs:")
		for _, s := range r.Specs {
			fmt.Printf("  - %s (%d lines)\n", s.Path, s.Lines)
			for id, tests := range s.Requirements {
				fmt.Printf("      [%s] -> %v\n", id, tests)
			}
		}
	}
	if len(r.ActiveEPs) > 0 {
		fmt.Println("\nActive EPs:")
		for _, ep := range r.ActiveEPs {
			fmt.Printf("  - %s (%s, status=%s, target=%s, reqs=%v)\n", ep.Path, ep.ID, ep.Status, ep.TargetSpec, ep.ReqIDs)
		}
	}
}
