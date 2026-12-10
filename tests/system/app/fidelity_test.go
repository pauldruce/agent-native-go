package system_test

import (
	"os"
	"os/exec"
	"path/filepath"
)

func (s *SystemTestSuite) TestBinaryVersionFidelity() {
	cmd := exec.Command(s.binPath, "version")
	out, err := cmd.CombinedOutput()
	s.Require().NoError(err, "failed to run binary: %v\nOutput: %s", err, string(out))
	s.Contains(string(out), "app version:")
}

func (s *SystemTestSuite) TestBinaryUpdateFidelity() {
	tempDir := s.T().TempDir()
	staging := filepath.Join(tempDir, "staging")
	target := filepath.Join(tempDir, "installed")

	s.Require().NoError(os.MkdirAll(staging, 0755))
	s.Require().NoError(os.MkdirAll(target, 0755))
	s.Require().NoError(os.WriteFile(filepath.Join(target, "version.txt"), []byte("v1.0.0"), 0644))

	cmd := exec.Command(s.binPath, "update", staging, target, "v2.5.0")
	out, err := cmd.CombinedOutput()
	s.Require().NoError(err, "binary update failed: %v\nOutput: %s", err, string(out))

	data, err := os.ReadFile(filepath.Join(target, "version.txt"))
	s.Require().NoError(err)
	s.Equal("v2.5.0", string(data))
}

func (s *SystemTestSuite) TestBinaryHistoryFlagsFidelity() {
	for _, args := range [][]string{
		{"history"},
		{"history", "--limit", "10"},
		{"history", "--all"},
	} {
		cmd := exec.Command(s.binPath, args...)
		out, err := cmd.CombinedOutput()
		s.Require().NoError(err, "app %v failed: %v\nOutput: %s", args, err, string(out))
	}

	for _, args := range [][]string{
		{"history", "--limit", "0"},
		{"history", "--all", "--limit", "2"},
	} {
		cmd := exec.Command(s.binPath, args...)
		out, err := cmd.CombinedOutput()
		s.Require().Error(err, "app %v should fail", args)
		s.Contains(string(out), "usage: history")
	}
}
