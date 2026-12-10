package claude

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"math/big"

	"github.com/MobasirSarkar/beyondsleep/internal/money"
)

//sumtype:decl
type Exit interface{ isExit() }

type Finished struct{}

type BudgetSpent struct{}

type Crashed struct{ Detail string }

type Stopped struct{}

func (Finished) isExit()    {}
func (BudgetSpent) isExit() {}
func (Crashed) isExit()     {}
func (Stopped) isExit()     {}

//sumtype:decl
type Cost interface{ isCost() }

type KnownCost struct{ Total money.USD }

type UnknownCost struct{}

func (KnownCost) isCost()   {}
func (UnknownCost) isCost() {}

//sumtype:decl
type Output interface{ isOutput() }

type NoOutput struct{}

type StructuredOutput struct{ JSON []byte }

func (NoOutput) isOutput()         {}
func (StructuredOutput) isOutput() {}

type Result struct {
	Exit   Exit
	Cost   Cost
	Output Output
}

type resultLine struct {
	Type       string         `json:"type"`
	Subtype    string         `json:"subtype"`
	IsError    bool           `json:"is_error"`
	TotalCost  jsontext.Value `json:"total_cost_usd"`
	Structured jsontext.Value `json:"structured_output,omitzero"`
}

func parseResultLine(line []byte) (Result, error) {
	var parsed resultLine
	if err := json.Unmarshal(line, &parsed); err != nil {
		return Result{}, err
	}
	return Result{Exit: exitFor(parsed), Cost: costFor(parsed.TotalCost), Output: outputFor(parsed.Structured)}, nil
}

func isResultLine(line []byte) bool {
	var head struct {
		Type string `json:"type"`
	}
	return json.Unmarshal(line, &head) == nil && head.Type == "result"
}

func exitFor(parsed resultLine) Exit {
	switch {
	case parsed.Subtype == "success" && !parsed.IsError:
		return Finished{}
	case parsed.Subtype == "error_max_budget_usd":
		return BudgetSpent{}
	}
	return Crashed{Detail: "claude ended with " + parsed.Subtype}
}

func costFor(total jsontext.Value) Cost {
	dollars, parsed := new(big.Rat).SetString(string(total))
	if !parsed || dollars.Sign() < 0 {
		return UnknownCost{}
	}
	cents := new(big.Rat).Mul(dollars, big.NewRat(100, 1))
	rounded := roundHalfUp(cents)
	if !rounded.IsInt64() {
		return UnknownCost{}
	}
	usd, err := money.FromCents(rounded.Int64())
	if err != nil {
		return UnknownCost{}
	}
	return KnownCost{Total: usd}
}

func outputFor(raw jsontext.Value) Output {
	if len(raw) == 0 || string(raw) == "null" {
		return NoOutput{}
	}
	return StructuredOutput{JSON: raw}
}

func roundHalfUp(value *big.Rat) *big.Int {
	twice := new(big.Int).Mul(value.Num(), big.NewInt(2))
	twice.Add(twice, value.Denom())
	return twice.Quo(twice, new(big.Int).Mul(value.Denom(), big.NewInt(2)))
}
