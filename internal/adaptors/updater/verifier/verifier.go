package verifier

import (
	"errors"
	"strings"
)

type Verifier struct{}

func New() *Verifier {
	return &Verifier{}
}

func (v *Verifier) VerifyVersion(version string) error {
	version = strings.TrimSpace(version)
	if version == "" {
		return errors.New("empty version string")
	}
	return nil
}
