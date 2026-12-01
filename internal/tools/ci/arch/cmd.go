package arch

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
	"github.com/spf13/cobra"
)

// NewCmd constructs the `arch` command group (map, inspect, render, check).
func NewCmd() *cobra.Command {
	var manifestPath string

	cmd := &cobra.Command{
		Use:   "arch",
		Short: "Query live architecture, linked C4 docs, D2 diagrams, and boundary drift",
		Long: `Layout-agnostic architecture navigation and verification tool.
Ties high-level C4 documentation (docs/arch.yaml + docs/architecture.md + D2 SVGs)
to derived Go entrypoint reachability, external I/O boundaries, and toolchain hygiene.`,
	}
	cmd.PersistentFlags().StringVar(&manifestPath, "manifest", defaultManifestPath, "Path to architecture manifest relative to repo root")

	cmd.AddCommand(
		newMapCmd(&manifestPath),
		newInspectCmd(&manifestPath),
		newRenderCmd(&manifestPath),
		newCheckCmd(&manifestPath),
	)
	return cmd
}

func newMapCmd(manifestPath *string) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "map",
		Short: "Show C4 L1/L2 map with live package counts and doc links",
		RunE: func(cmd *cobra.Command, args []string) error {
			root := shared.FindModuleRoot()
			report, err := BuildMap(root, *manifestPath)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(report)
			}
			printMapHuman(report)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Emit machine-readable JSON")
	return cmd
}

func newInspectCmd(manifestPath *string) *cobra.Command {
	var asJSON bool
	var limit int
	cmd := &cobra.Command{
		Use:   "inspect <container-id|system-id|package-path>",
		Short: "Return linked C4 doc excerpt plus derived Go packages, imports, and tests",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root := shared.FindModuleRoot()
			report, err := Inspect(root, *manifestPath, args[0], limit)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(report)
			}
			printInspectHuman(report)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Emit machine-readable JSON")
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum number of packages to return")
	return cmd
}

func newRenderCmd(manifestPath *string) *cobra.Command {
	var d2Only bool
	cmd := &cobra.Command{
		Use:   "render",
		Short: "Generate committed D2 C4 diagram sources from arch.yaml and render SVGs via d2",
		RunE: func(cmd *cobra.Command, args []string) error {
			root := shared.FindModuleRoot()
			files, err := RenderDiagrams(root, *manifestPath, !d2Only)
			if err != nil {
				return err
			}
			for _, f := range files {
				fmt.Printf("  [rendered] %s\n", f)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&d2Only, "d2-only", false, "Write .d2 source files only without invoking d2 CLI")
	return cmd
}

func newCheckCmd(manifestPath *string) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Verify manifest, doc policy/anchors, SVG+D2 hashes, entrypoints, reachability, and toolchain config",
		RunE: func(cmd *cobra.Command, args []string) error {
			root := shared.FindModuleRoot()
			rep, err := Check(root, *manifestPath)
			if err != nil {
				return err
			}
			if asJSON {
				if err := printJSON(rep); err != nil {
					return err
				}
				if !rep.OK {
					cmd.SilenceErrors = true
					return fmt.Errorf("%d architecture diagnostic(s) failed", len(rep.Diagnostics))
				}
				return nil
			}
			if !rep.OK {
				fmt.Printf("Architecture verification failed (%d diagnostics):\n", len(rep.Diagnostics))
				for i, d := range rep.Diagnostics {
					fmt.Printf("  [%d] %s (%s) [%s]: %s\n      fix: %s\n", i+1, d.Code, d.Severity, d.Subject, d.Message, d.FixHint)
				}
				return fmt.Errorf("%d architecture diagnostic(s) failed", len(rep.Diagnostics))
			}
			fmt.Println("  [OK] Architecture manifest, doc links, SVG diagrams, entrypoints, reachability, and toolchain verified.")
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Emit machine-readable JSON")
	return cmd
}

func printJSON(v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

func printMapHuman(r *MapReport) {
	fmt.Printf("System: %s (%s)\n  Doc: %s\n\n", r.System.Name, r.Module, r.System.Doc)
	fmt.Println("Containers (C4 L2):")
	for _, c := range r.Containers {
		fmt.Printf("  - %-10s role=%-8s entrypoint=%-18s pkgs=%-2d doc=%s\n", c.ID, c.Role, c.Entrypoint, c.PackageCount, c.Doc)
	}
	fmt.Println("\nExternal Systems (C4 L1):")
	for _, s := range r.Systems {
		fmt.Printf("  - %-10s adaptors=%v\n", s.ID, s.Adaptors)
	}
}

func printInspectHuman(r *InspectReport) {
	fmt.Printf("[%s] %s\n", strings.ToUpper(r.Kind), r.Name)
	if r.Description != "" {
		fmt.Printf("  %s\n", r.Description)
	}
	if r.DocRef != "" {
		fmt.Printf("  Doc: %s\n", r.DocRef)
	}
	if len(r.Containers) > 0 {
		fmt.Printf("  Containers: %v\n", r.Containers)
	}
	if len(r.SystemTests) > 0 {
		fmt.Printf("  System Tests: %v\n", r.SystemTests)
	}
	fmt.Printf("  Packages (%d of %d):\n", len(r.Packages), r.TotalPackages)
	for _, p := range r.Packages {
		fmt.Printf("    * %s (pkg %s)\n", p.RelPath, p.PackageName)
		if len(p.GoFiles) > 0 {
			fmt.Printf("        files:   %v\n", p.GoFiles)
		}
		if len(p.InternalImports) > 0 {
			fmt.Printf("        imports: %v\n", p.InternalImports)
		}
		if len(p.ImportedBy) > 0 {
			fmt.Printf("        used_by: %v\n", p.ImportedBy)
		}
		if len(p.TestFiles) > 0 {
			fmt.Printf("        tests:   %v\n", p.TestFiles)
		}
	}
	if r.Truncated {
		fmt.Println("  (output truncated; pass --limit to show more)")
	}
	if r.DocExcerpt != "" {
		fmt.Println("\n--- Linked Doc Excerpt ---")
		fmt.Println(r.DocExcerpt)
	}
}
