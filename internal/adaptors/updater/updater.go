package updater

import (
	"fmt"
	"github.com/pauldruce/agent-native-go/internal/adaptors/updater/filesystem"
	"github.com/pauldruce/agent-native-go/internal/adaptors/updater/verifier"
)

type FileSystem interface {
	StageVersion(stagingDir, version string) error
	Replace(stagingDir, targetDir string) error
}

type VersionVerifier interface {
	VerifyVersion(version string) error
}

type Service struct {
	fs       FileSystem
	verifier VersionVerifier
}

func New() *Service {
	return &Service{
		fs:       filesystem.New(),
		verifier: verifier.New(),
	}
}

func NewWithComponents(fs FileSystem, v VersionVerifier) *Service {
	return &Service{
		fs:       fs,
		verifier: v,
	}
}

var defaultService = New()

func (s *Service) ApplyUpdate(stagingDir, targetDir, version string) error {
	if err := s.verifier.VerifyVersion(version); err != nil {
		return fmt.Errorf("version verification failed: %w", err)
	}

	if err := s.fs.StageVersion(stagingDir, version); err != nil {
		return err
	}

	return s.fs.Replace(stagingDir, targetDir)
}

func ApplyUpdate(stagingDir, targetDir, version string) error {
	return defaultService.ApplyUpdate(stagingDir, targetDir, version)
}
