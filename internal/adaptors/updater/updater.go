package updater

import "fmt"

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

func NewWithComponents(fs FileSystem, v VersionVerifier) *Service {
	return &Service{
		fs:       fs,
		verifier: v,
	}
}

func (s *Service) ApplyUpdate(stagingDir, targetDir, version string) error {
	if err := s.verifier.VerifyVersion(version); err != nil {
		return fmt.Errorf("version verification failed: %w", err)
	}

	if err := s.fs.StageVersion(stagingDir, version); err != nil {
		return err
	}

	return s.fs.Replace(stagingDir, targetDir)
}
