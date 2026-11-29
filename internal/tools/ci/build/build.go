package build

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
)

// NewCmd constructs the build command.
func NewCmd() *cobra.Command {
	var version string
	var outDir string

	cmd := &cobra.Command{
		Use:   "build",
		Short: "Cross-compile multi-platform binaries and generate SHA-256 checksums",
		Long: `Stage 2 cross-compilation pipeline that builds discovered runtime binaries for Linux (amd64),
macOS (arm64, amd64), and Windows (amd64.exe) using CGO_ENABLED=0 and ldflags injection,
then generates cryptographic SHA-256 checksums.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println("=== [Stage 2: Cross-Compilation Build] ===")

			ver := version
			if ver == "" {
				ver = os.Getenv("APP_VERSION")
			}
			if ver == "" {
				ver = "1.0.0-rc1"
			}

			return CrossCompile(ver, outDir)
		},
	}

	cmd.Flags().StringVar(&version, "version", "", "Application version string (defaults to $APP_VERSION or '1.0.0-rc1')")
	cmd.Flags().StringVar(&outDir, "out", "dist", "Output directory for compiled binaries and checksums")

	return cmd
}

// BuiltArtifact tracks a generated binary for checksum generation.
type BuiltArtifact struct {
	BinaryName string
}

// CrossCompile builds all discovered runtime binaries in the current repository root.
func CrossCompile(version, outputDir string) error {
	return CrossCompileInDir(shared.FindModuleRoot(), version, outputDir)
}

// CrossCompileInDir discovers runtime binaries under root and cross-compiles them for DefaultBuildTargets.
func CrossCompileInDir(root, version, outputDir string) error {
	programs, err := shared.DiscoverRuntimeMains(root)
	if err != nil {
		return fmt.Errorf("failed to discover runtime binaries: %w", err)
	}
	if len(programs) == 0 {
		fmt.Println("--> No runtime main packages found; skipping cross-compilation.")
		return nil
	}

	resolvedOutDir := outputDir
	if !filepath.IsAbs(resolvedOutDir) {
		resolvedOutDir = filepath.Join(root, outputDir)
	}
	if err := os.MkdirAll(resolvedOutDir, 0755); err != nil {
		return fmt.Errorf("failed to create output dir: %w", err)
	}

	var artifacts []BuiltArtifact

	fmt.Printf("==> Cross-compiling application (Version: %s) into %s/\n", version, resolvedOutDir)

	for _, prog := range programs {
		pkgArg := "."
		if prog.RelPath != "." {
			pkgArg = "./" + prog.RelPath
		}
		for _, t := range shared.DefaultBuildTargets {
			ext := ""
			if t.OS == "windows" {
				ext = ".exe"
			}
			binName := fmt.Sprintf("%s-%s-%s%s", prog.Name, t.OS, t.Arch, ext)
			outPath := filepath.Join(resolvedOutDir, binName)
			artifacts = append(artifacts, BuiltArtifact{BinaryName: binName})

			fmt.Printf("--> Compiling %s for %s/%s -> %s\n", prog.Name, t.OS, t.Arch, outPath)

			cmd := exec.Command("go", "build",
				"-ldflags", fmt.Sprintf("-s -w -X 'main.Version=%s'", version),
				"-o", outPath,
				pkgArg,
			)
			cmd.Dir = root
			cmd.Env = append(os.Environ(),
				"CGO_ENABLED=0",
				"GOOS="+t.OS,
				"GOARCH="+t.Arch,
			)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr

			if err := cmd.Run(); err != nil {
				return fmt.Errorf("failed to compile %s for %s/%s: %w", prog.Name, t.OS, t.Arch, err)
			}
		}
	}

	return generateChecksums(resolvedOutDir, artifacts)
}

func generateChecksums(outputDir string, artifacts []BuiltArtifact) (err error) {
	checksumFilePath := filepath.Join(outputDir, "checksums.sha256")
	checksumFile, err := os.Create(checksumFilePath)
	if err != nil {
		return fmt.Errorf("failed to create checksums file: %w", err)
	}
	defer func() {
		if closeErr := checksumFile.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("failed to close checksums file: %w", closeErr)
		}
	}()

	fmt.Println("==> Generating SHA256 checksums (pure Go)...")
	for _, art := range artifacts {
		binPath := filepath.Join(outputDir, art.BinaryName)
		f, err := os.Open(binPath)
		if err != nil {
			return fmt.Errorf("failed to open %s for checksumming: %w", binPath, err)
		}
		h := sha256.New()
		_, copyErr := io.Copy(h, f)
		closeErr := f.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}

		hashStr := hex.EncodeToString(h.Sum(nil))
		line := fmt.Sprintf("%s  %s\n", hashStr, art.BinaryName)
		if _, err := checksumFile.WriteString(line); err != nil {
			return err
		}
	}

	fmt.Printf("==> Build complete. Checksums written to %s\n", checksumFilePath)
	return nil
}
