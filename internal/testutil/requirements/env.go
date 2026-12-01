package requirements

import "os"

// IsCI returns true if the current execution context is an automated continuous integration pipeline.
func IsCI() bool {
	return os.Getenv("CI") != "" ||
		os.Getenv("TEAMCITY_VERSION") != "" ||
		os.Getenv("GITHUB_ACTIONS") != "" ||
		os.Getenv("GITLAB_CI") != ""
}
