//go:build wireinject
// +build wireinject

package main

import (
	"github.com/google/wire"

	"github.com/pauldruce/agent-native-go/internal/adaptors/calculator"
	"github.com/pauldruce/agent-native-go/internal/adaptors/calculator/basic"
	"github.com/pauldruce/agent-native-go/internal/adaptors/calculator/matlab"
	"github.com/pauldruce/agent-native-go/internal/adaptors/calculator/scientific"
	"github.com/pauldruce/agent-native-go/internal/adaptors/calculator/vibe"
	"github.com/pauldruce/agent-native-go/internal/adaptors/external/agy"
	"github.com/pauldruce/agent-native-go/internal/adaptors/external/claudecode"
	"github.com/pauldruce/agent-native-go/internal/adaptors/external/filesystems/storage/history"
	externalmatlab "github.com/pauldruce/agent-native-go/internal/adaptors/external/matlab"
	"github.com/pauldruce/agent-native-go/internal/adaptors/external/platform/display"
	"github.com/pauldruce/agent-native-go/internal/adaptors/updater"
	"github.com/pauldruce/agent-native-go/internal/adaptors/updater/filesystem"
	"github.com/pauldruce/agent-native-go/internal/adaptors/updater/verifier"
	"github.com/pauldruce/agent-native-go/internal/usecases/app"
)

var CalculatorSet = wire.NewSet(
	basic.New,
	wire.Bind(new(calculator.BasicEngine), new(*basic.Engine)),
	scientific.New,
	wire.Bind(new(calculator.ScientificEngine), new(*scientific.Engine)),
	externalmatlab.NewClient,
	wire.Bind(new(matlab.Client), new(*externalmatlab.Client)),
	matlab.New,
	wire.Bind(new(calculator.MatlabEngine), new(*matlab.Engine)),
	claudecode.NewClient,
	wire.Bind(new(vibe.ClaudeClient), new(*claudecode.Client)),
	agy.NewClient,
	wire.Bind(new(vibe.AgyClient), new(*agy.Client)),
	vibe.New,
	wire.Bind(new(calculator.VibeEngine), new(*vibe.RouterEngine)),
	calculator.NewWithAllEngines,
	wire.Bind(new(app.Calculator), new(*calculator.Service)),
)

var UpdaterSet = wire.NewSet(
	filesystem.New,
	wire.Bind(new(updater.FileSystem), new(*filesystem.OSFileSystem)),
	verifier.New,
	wire.Bind(new(updater.VersionVerifier), new(*verifier.Verifier)),
	updater.NewWithComponents,
	wire.Bind(new(app.Updater), new(*updater.Service)),
)

var PlatformSet = wire.NewSet(
	display.New,
	wire.Bind(new(app.Displayer), new(*display.TerminalDisplay)),
)

var StorageSet = wire.NewSet(
	history.New,
	wire.Bind(new(app.HistoryStore), new(*history.MemoryStore)),
)

func InitializeApp(version string) *app.App {
	wire.Build(
		CalculatorSet,
		UpdaterSet,
		PlatformSet,
		StorageSet,
		app.NewApp,
	)
	return nil
}
