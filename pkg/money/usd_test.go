package money_test

import (
	"testing"

	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

func TestParseUSD(t *testing.T) {
	accepted := map[string]string{"20": "20.00", "12.5": "12.50", "0.01": "0.01", "10000": "10000.00", "7.": "7.00"}
	for raw, want := range accepted {
		usd, err := money.ParseUSD(raw)
		if err != nil || usd.String() != want {
			t.Errorf("%q: got %v, %v; want %s", raw, usd, err, want)
		}
	}
	for _, raw := range []string{"", "0", "0.00", "-5", "1e9", "1.234", "10001", "10000.01", ".5", "five", "9223372036854775807"} {
		if _, err := money.ParseUSD(raw); err == nil {
			t.Errorf("%q: want an error", raw)
		}
	}
}

func TestParseCostTakesZero(t *testing.T) {
	cost, err := money.ParseCost("0.00")
	if err != nil || cost.Cents() != 0 {
		t.Fatalf("got %v, %v", cost, err)
	}
	if _, err := money.ParseCost("-1"); err == nil {
		t.Fatal("a negative cost must be an error")
	}
}

func TestArithmeticStaysInRange(t *testing.T) {
	budget, _ := money.ParseUSD("20")
	spent, _ := money.ParseUSD("26.40")
	if left := budget.Minus(spent); left.Cents() != 0 {
		t.Errorf("overspent: got %s, want 0.00", left)
	}
	if left := spent.Minus(budget); left.String() != "6.40" {
		t.Errorf("left: got %s", left)
	}
	most, _ := money.ParseUSD("10000")
	if sum := most.Plus(budget); sum != most {
		t.Errorf("sum: got %s, want the cap", sum)
	}
	if !budget.Less(spent) || spent.Less(budget) {
		t.Error("Less is wrong")
	}
}

func FuzzParseCost(f *testing.F) {
	for _, seed := range []string{"0", "20", "12.50", "-1", "10000.01", ""} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		cost, err := money.ParseCost(raw)
		if err != nil {
			return
		}
		if cost.Cents() < 0 || cost.Cents() > 1_000_000 {
			t.Fatalf("%q: %d cents is out of range", raw, cost.Cents())
		}
		again, err := money.ParseCost(cost.String())
		if err != nil || again != cost {
			t.Fatalf("%q: %s does not round-trip", raw, cost)
		}
	})
}
