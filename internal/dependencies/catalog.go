package dependencies

type ToolSpec struct {
	DisplayName  string
	Versions     []string
	DefaultPaths map[string][]string
}

var Catalog = map[string]ToolSpec{
	"matlab": {
		DisplayName: "MATLAB",
		Versions:    []string{"R2020b", "R2023a", "R2024a", "R2024b", "R2025a", "R2025b"},
		DefaultPaths: map[string][]string{
			"darwin":  {"/Applications/MATLAB_%s.app/bin/matlab"},
			"linux":   {"/usr/local/MATLAB/%s/bin/matlab", "/opt/matlab/%s/bin/matlab"},
			"windows": {`C:\Program Files\MATLAB\%s\bin\matlab.exe`},
		},
	},
	"claude": {
		DisplayName: "Claude",
		Versions:    []string{"latest"},
		DefaultPaths: map[string][]string{
			"darwin":  {"~/.local/bin/claude", "~/.local/share/mise/shims/claude", "/usr/local/bin/claude"},
			"linux":   {"~/.local/bin/claude", "~/.local/share/mise/shims/claude", "/usr/bin/claude"},
			"windows": {`%USERPROFILE%\.local\bin\claude.exe`},
		},
	},
	"agy": {
		DisplayName: "Agy",
		Versions:    []string{"latest"},
		DefaultPaths: map[string][]string{
			"darwin":  {"~/.local/bin/agy", "~/.local/share/mise/shims/agy", "/usr/local/bin/agy"},
			"linux":   {"~/.local/bin/agy", "~/.local/share/mise/shims/agy", "/usr/bin/agy"},
			"windows": {`%USERPROFILE%\.local\bin\agy.exe`},
		},
	},
}
