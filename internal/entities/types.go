package entities

type CalcMode string

const (
	ModeBasic      CalcMode = "basic"
	ModeScientific CalcMode = "scientific"
	ModeMatlab     CalcMode = "matlab"
	ModeVibe       CalcMode = "vibe"
)

type Record struct {
	Operation string `json:"operation"`
	Result    int    `json:"result"`
}
