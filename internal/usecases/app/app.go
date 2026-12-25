package app

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/pauldruce/agent-native-go/internal/entities"
)

const defaultHistoryLimit = 5

type calcOutputFormat string

const (
	outputText calcOutputFormat = "text"
	outputRaw  calcOutputFormat = "raw"
	outputJSON calcOutputFormat = "json"
)

type calcJSONResult struct {
	Mode      entities.CalcMode `json:"mode"`
	Operation string            `json:"operation"`
	Result    string            `json:"result"`
}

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
	format, rest, err := parseCalcFlags(args[1:])
	if err != nil {
		return err
	}
	if len(rest) == 0 {
		return fmt.Errorf("usage: calc [--output|-o <text|raw|json>] <basic|scientific|matlab|vibe> <args...> or calc <add|mul|div> <a> <b>")
	}

	firstArg := rest[0]
	var mode entities.CalcMode
	var opOrExpr string
	var operands []int

	switch firstArg {
	case "basic":
		if len(rest) < 4 {
			return fmt.Errorf("usage: calc basic <add|mul|div> <a> <b>")
		}
		valA, valB, err := parseTwoInts(rest[2:4])
		if err != nil {
			return err
		}
		mode = entities.ModeBasic
		opOrExpr = rest[1]
		operands = []int{valA, valB}

	case "scientific":
		if len(rest) < 4 {
			return fmt.Errorf("usage: calc scientific <pow> <a> <b>")
		}
		valA, valB, err := parseTwoInts(rest[2:4])
		if err != nil {
			return err
		}
		mode = entities.ModeScientific
		opOrExpr = rest[1]
		operands = []int{valA, valB}

	case "matlab":
		if len(rest) < 2 {
			return fmt.Errorf("usage: calc matlab \"<expression>\"")
		}
		mode = entities.ModeMatlab
		opOrExpr = strings.Join(rest[1:], " ")

	case "vibe":
		if len(rest) < 2 {
			return fmt.Errorf("usage: calc vibe \"<prompt>\" or calc vibe <claude|agy> \"<prompt>\"")
		}
		mode = entities.ModeVibe
		if len(rest) >= 3 && (strings.EqualFold(rest[1], "claude") || strings.EqualFold(rest[1], "agy")) {
			opOrExpr = fmt.Sprintf("%s: %s", strings.ToLower(rest[1]), strings.Join(rest[2:], " "))
		} else {
			opOrExpr = strings.Join(rest[1:], " ")
		}

	case "add", "mul", "div":
		if len(rest) < 3 {
			return fmt.Errorf("usage: calc %s <a> <b>", firstArg)
		}
		valA, valB, err := parseTwoInts(rest[1:3])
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

	formatted, err := formatCalcOutput(format, mode, opOrExpr, resStr)
	if err != nil {
		return err
	}
	a.disp.ShowMessage(formatted)
	return nil
}

func parseCalcFlags(args []string) (calcOutputFormat, []string, error) {
	fs := flag.NewFlagSet("calc", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var out string
	fs.StringVar(&out, "output", string(outputText), "output format: text, raw, json")
	fs.StringVar(&out, "o", string(outputText), "output format (shorthand)")

	if err := fs.Parse(args); err != nil {
		return "", nil, fmt.Errorf("usage: calc [--output|-o <text|raw|json>] <basic|scientific|matlab|vibe> <args...>: %w", err)
	}

	format := calcOutputFormat(strings.ToLower(strings.TrimSpace(out)))
	switch format {
	case outputText, outputRaw, outputJSON:
		return format, fs.Args(), nil
	default:
		return "", nil, fmt.Errorf("invalid output format %q: must be one of text, raw, json", out)
	}
}

func formatCalcOutput(format calcOutputFormat, mode entities.CalcMode, opOrExpr, resStr string) (string, error) {
	switch format {
	case outputRaw:
		return resStr, nil
	case outputJSON:
		payload, err := json.Marshal(calcJSONResult{
			Mode:      mode,
			Operation: opOrExpr,
			Result:    resStr,
		})
		if err != nil {
			return "", fmt.Errorf("failed to marshal JSON output: %w", err)
		}
		return string(payload), nil
	default:
		return fmt.Sprintf("[Result] %s", resStr), nil
	}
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
