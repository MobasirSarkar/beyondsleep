package safetext_test

import (
	"os"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/leakcheck"
)

func TestMain(m *testing.M) {
	os.Exit(leakcheck.Main(m))
}
