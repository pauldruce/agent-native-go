package shared

// TargetOSArch identifies an OS/architecture pair compiled by CI.
type TargetOSArch struct {
	OS   string
	Arch string
}

// DefaultBuildTargets is the canonical cross-compilation matrix shared across build and arch checks.
var DefaultBuildTargets = []TargetOSArch{
	{OS: "linux", Arch: "amd64"},
	{OS: "darwin", Arch: "arm64"},
	{OS: "darwin", Arch: "amd64"},
	{OS: "windows", Arch: "amd64"},
}

// GoModInfo holds metadata parsed from go.mod.
type GoModInfo struct {
	ModulePath string
}

// RuntimeBinary describes a discovered runtime `package main` executable.
type RuntimeBinary struct {
	Name       string
	RelPath    string
	ImportPath string
}

// PackageInfo represents Go package metadata discovered via in-process AST parsing or `go list`.
type PackageInfo struct {
	ImportPath    string   `json:"ImportPath"`
	Dir           string   `json:"Dir"`
	PackageName   string   `json:"PackageName,omitempty"`
	GoFiles       []string `json:"GoFiles,omitempty"`
	Imports       []string `json:"Imports"`
	TestImports   []string `json:"TestImports"`
	XTestImports  []string `json:"XTestImports"`
	TestFiles     []string `json:"TestFiles,omitempty"`
	Artifacts     []string `json:"Artifacts,omitempty"`
	Requires      []string `json:"Requires,omitempty"`
	HasWireInject bool     `json:"HasWireInject,omitempty"`
}
