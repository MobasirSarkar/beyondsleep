package claude

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"math/big"

	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

func (Finished) isExit()    {}
func (BudgetSpent) isExit() {}
func (Crashed) isExit()     {}
func (Stopped) isExit()     {}

func (KnownCost) isCost()   {}
func (UnknownCost) isCost() {}

func (NoOutput) isOutput()         {}
func (StructuredOutput) isOutput() {}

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
