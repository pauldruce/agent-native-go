package app

import (
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/pauldruce/agent-native-go/internal/entities"
)

const defaultHistoryLimit = 5

type Calculator interface {
	Calculate(mode entities.CalcMode, opOrExpr string, operands ...int) (string, error)
}

type Updater interface {
	ApplyUpdate(stagedDir, targetDir, version string) error
}

type Displayer interface {
	ShowMessage(msg string)
	ShowError(err error)
}

type HistoryStore interface {
	Save(record entities.Record) error
	GetRecent(limit int) ([]entities.Record, error)
}

type App struct {
	calc    Calculator
	upd     Updater
	disp    Displayer
	store   HistoryStore
	version string
}

func NewApp(
	calc Calculator,
	upd Updater,
	disp Displayer,
	store HistoryStore,
	version string,
) *App {
	return &App{
		calc:    calc,
		upd:     upd,
		disp:    disp,
		store:   store,
		version: version,
	}
}

func (a *App) Run(args []string) error {
	if len(args) == 0 {
		a.disp.ShowMessage(fmt.Sprintf("App Version: %s", a.version))
		a.disp.ShowMessage("Commands: calc <basic|scientific|matlab|vibe> <args...>, history [--limit <n>|--all], update <staged> <target> <ver>, version")
		return nil
	}

	switch args[0] {
	case "version":
		a.disp.ShowMessage(fmt.Sprintf("app version: %s", a.version))
		return nil

	case "calc":
		return a.runCalc(args)

	case "history":
		return a.runHistory(args[1:])

	case "update":
		return a.runUpdate(args)

	default:
		return fmt.Errorf("unknown command: %s", args[0])
	}
}

func (a *App) runCalc(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: calc <basic|scientific|matlab|vibe> <args...> or calc <add|mul> <a> <b>")
	}

	firstArg := args[1]
	var mode entities.CalcMode
	var opOrExpr string
	var operands []int

	switch firstArg {
	case "basic":
		if len(args) < 5 {
			return fmt.Errorf("usage: calc basic <add|mul|div> <a> <b>")
		}
		valA, valB, err := parseTwoInts(args[3:5])
		if err != nil {
			return err
		}
		mode = entities.ModeBasic
		opOrExpr = args[2]
		operands = []int{valA, valB}

	case "scientific":
		if len(args) < 5 {
			return fmt.Errorf("usage: calc scientific <pow> <a> <b>")
		}
		valA, valB, err := parseTwoInts(args[3:5])
		if err != nil {
			return err
		}
		mode = entities.ModeScientific
		opOrExpr = args[2]
		operands = []int{valA, valB}

	case "matlab":
		if len(args) < 3 {
			return fmt.Errorf("usage: calc matlab \"<expression>\"")
		}
		mode = entities.ModeMatlab
		opOrExpr = strings.Join(args[2:], " ")

	case "vibe":
		if len(args) < 3 {
			return fmt.Errorf("usage: calc vibe \"<prompt>\" or calc vibe <claude|agy> \"<prompt>\"")
		}
		mode = entities.ModeVibe
		if len(args) >= 4 && (strings.EqualFold(args[2], "claude") || strings.EqualFold(args[2], "agy")) {
			opOrExpr = fmt.Sprintf("%s: %s", strings.ToLower(args[2]), strings.Join(args[3:], " "))
		} else {
			opOrExpr = strings.Join(args[2:], " ")
		}

	case "add", "mul", "div":
		if len(args) < 4 {
			return fmt.Errorf("usage: calc %s <a> <b>", firstArg)
		}
		valA, valB, err := parseTwoInts(args[2:4])
		if err != nil {
			return err
		}
		mode = entities.ModeBasic
		opOrExpr = firstArg
		operands = []int{valA, valB}

	default:
		return fmt.Errorf("unknown calc mode or operation: %s", firstArg)
	}

	resStr, err := a.calc.Calculate(mode, opOrExpr, operands...)
	if err != nil {
		return err
	}

	if intRes, err := strconv.Atoi(resStr); err == nil {
		if err := a.store.Save(entities.Record{
			Operation: fmt.Sprintf("[%s] %s", mode, opOrExpr),
			Result:    intRes,
		}); err != nil {
			return fmt.Errorf("failed to save history: %w", err)
		}
	}

	a.disp.ShowMessage(fmt.Sprintf("[Result] %s", resStr))
	return nil
}

func (a *App) runHistory(args []string) error {
	fs := flag.NewFlagSet("history", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var (
		limit int
		all   bool
	)
	fs.IntVar(&limit, "limit", defaultHistoryLimit, "maximum number of recent entries to show")
	fs.BoolVar(&all, "all", false, "show all history entries")

	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("usage: history [--limit <n>|--all]: %w", err)
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("usage: history [--limit <n>|--all]: unexpected argument %q", fs.Arg(0))
	}

	limitSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "limit" {
			limitSet = true
		}
	})
	if all && limitSet {
		return fmt.Errorf("usage: history [--limit <n>|--all]: cannot combine --limit and --all")
	}
	if limitSet && limit <= 0 {
		return fmt.Errorf("usage: history [--limit <n>|--all]: --limit must be greater than 0")
	}
	if all {
		limit = 0
	}

	records, err := a.store.GetRecent(limit)
	if err != nil {
		return fmt.Errorf("failed to fetch history: %w", err)
	}
	for i, r := range records {
		a.disp.ShowMessage(fmt.Sprintf("[%d] %s = %d", i+1, r.Operation, r.Result))
	}
	return nil
}

func (a *App) runUpdate(args []string) error {
	if len(args) < 4 {
		return fmt.Errorf("usage: update <staged-dir> <target-dir> <version>")
	}
	stagedDir := args[1]
	targetDir := args[2]
	targetVer := args[3]

	if err := a.upd.ApplyUpdate(stagedDir, targetDir, targetVer); err != nil {
		return err
	}
	a.disp.ShowMessage(fmt.Sprintf("Successfully updated to %s", targetVer))
	return nil
}

func parseTwoInts(args []string) (int, int, error) {
	a, err := strconv.Atoi(args[0])
	if err != nil {
		return 0, 0, fmt.Errorf("invalid operand a: %w", err)
	}
	b, err := strconv.Atoi(args[1])
	if err != nil {
		return 0, 0, fmt.Errorf("invalid operand b: %w", err)
	}
	return a, b, nil
}
