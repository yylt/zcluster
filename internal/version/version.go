package version

var (
	gitCommit = "unknown"
	version   = "dev"
)

// GitCommit returns the short git SHA injected at build time.
func GitCommit() string { return gitCommit }

// Version returns the semantic version string injected at build time.
func Version() string { return version }
