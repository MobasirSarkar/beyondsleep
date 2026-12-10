package money_test

import (
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/money"
)

func TestParseUSD(t *testing.T) {
	accepted := map[string]string{"20": "20.00", "12.5": "12.50", "0.01": "0.01", "10000": "10000.00", "7.": "7.00"}
	for raw, want := range accepted {
		usd, err := money.ParseUSD(raw)
		if err != nil || usd.String() != want {
			t.Errorf("%q: got %v, %v; want %s", raw, usd, err, want)
		}
	}
	for _, raw := range []string{"", "0", "0.00", "-5", "1e9", "1.234", "10001", ".5", "five", "9223372036854775807"} {
		if _, err := money.ParseUSD(raw); err == nil {
			t.Errorf("%q: want an error", raw)
		}
	}
}
