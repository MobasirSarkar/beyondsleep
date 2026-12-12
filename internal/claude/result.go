package claude

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"math/big"

	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

func (Finished) isExit()    {}
func (BudgetSpent) isExit() {}
func (Crashed) isExit()     {}
func (Stopped) isExit()     {}
func (TabClosed) isExit()   {}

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

// Claude Code does not keep "type" first, so every top-level key is checked.
// A line cut at the size limit still yields the keys before the cut.
func eventType(line []byte) string {
	decoder := jsontext.NewDecoder(bytes.NewReader(line))
	if token, err := decoder.ReadToken(); err != nil || token.Kind() != '{' {
		return ""
	}
	for {
		key, err := decoder.ReadToken()
		if err != nil || key.Kind() != '"' {
			return ""
		}
		if key.String() != "type" {
			if decoder.SkipValue() != nil {
				return ""
			}
			continue
		}
		value, err := decoder.ReadToken()
		if err != nil || value.Kind() != '"' {
			return ""
		}
		return value.String()
	}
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
