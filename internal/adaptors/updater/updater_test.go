package updater_test

import (
	"errors"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/adaptors/updater"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_ApplyUpdate_Success(t *testing.T) {
	fsMock := NewMockFileSystem(t)
	verifierMock := NewMockVersionVerifier(t)

	verifierMock.EXPECT().VerifyVersion("v2.0.0").Return(nil).Once()
	fsMock.EXPECT().StageVersion("/tmp/staging", "v2.0.0").Return(nil).Once()
	fsMock.EXPECT().Replace("/tmp/staging", "/tmp/target").Return(nil).Once()

	svc := updater.NewWithComponents(fsMock, verifierMock)
	err := svc.ApplyUpdate("/tmp/staging", "/tmp/target", "v2.0.0")
	require.NoError(t, err)
}

func TestService_ApplyUpdate_VerifyError(t *testing.T) {
	fsMock := NewMockFileSystem(t)
	verifierMock := NewMockVersionVerifier(t)

	verifierMock.EXPECT().VerifyVersion("").Return(errors.New("empty version string")).Once()

	svc := updater.NewWithComponents(fsMock, verifierMock)
	err := svc.ApplyUpdate("/tmp/staging", "/tmp/target", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "version verification failed")
}

func TestService_ApplyUpdate_StageError(t *testing.T) {
	fsMock := NewMockFileSystem(t)
	verifierMock := NewMockVersionVerifier(t)

	verifierMock.EXPECT().VerifyVersion("v2.0.0").Return(nil).Once()
	fsMock.EXPECT().StageVersion("/tmp/staging", "v2.0.0").Return(errors.New("disk full")).Once()

	svc := updater.NewWithComponents(fsMock, verifierMock)
	err := svc.ApplyUpdate("/tmp/staging", "/tmp/target", "v2.0.0")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "disk full")
}

func TestService_ApplyUpdate_ReplaceError(t *testing.T) {
	fsMock := NewMockFileSystem(t)
	verifierMock := NewMockVersionVerifier(t)

	verifierMock.EXPECT().VerifyVersion("v2.0.0").Return(nil).Once()
	fsMock.EXPECT().StageVersion("/tmp/staging", "v2.0.0").Return(nil).Once()
	fsMock.EXPECT().Replace("/tmp/staging", "/tmp/target").Return(errors.New("permission denied")).Once()

	svc := updater.NewWithComponents(fsMock, verifierMock)
	err := svc.ApplyUpdate("/tmp/staging", "/tmp/target", "v2.0.0")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "permission denied")
}
