package account_test

import (
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/account"
)

var now = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

func mustAccount(t *testing.T, id, home string) account.Account {
	t.Helper()
	parsed, err := account.ParseID(id)
	if err != nil {
		t.Fatal(err)
	}
	folder, err := account.ParseHome(home)
	if err != nil {
		t.Fatal(err)
	}
	return account.Account{ID: parsed, Home: folder}
}

func TestPickTakesTheFirstAccountWithUsageLeft(t *testing.T) {
	selected := mustAccount(t, "41e5dad1-af99-4f5e-b97a-4a8d77e70307", "/home/u/.config/orca/claude-profiles/41e5dad1/home")
	system := mustAccount(t, "system", "/home/u/.claude")
	list := account.List{selected, system}

	if got := account.Pick(list, account.Rests{}, now); got != (account.Use{Account: selected}) {
		t.Fatalf("no rests: got %#v", got)
	}
	rests := account.Rests{selected.ID: now.Add(time.Hour)}
	if got := account.Pick(list, rests, now); got != (account.Use{Account: system}) {
		t.Fatalf("selected resting: got %#v", got)
	}
	rests[system.ID] = now.Add(30 * time.Minute)
	if got := account.Pick(list, rests, now); got != (account.AllResting{Until: now.Add(30 * time.Minute)}) {
		t.Fatalf("all resting: got %#v", got)
	}
	if got := account.Pick(list, rests, now.Add(time.Hour)); got != (account.Use{Account: selected}) {
		t.Fatalf("rest over: got %#v", got)
	}
	if got := account.Pick(nil, rests, now); got != (account.NoAccounts{}) {
		t.Fatalf("empty: got %#v", got)
	}
}

func TestParseRefusesWhatIsNotAnAccount(t *testing.T) {
	for _, raw := range []string{"", "-rf", "../x", "41E5DAD1-AF99-4F5E-B97A-4A8D77E70307"} {
		if _, err := account.ParseID(raw); err == nil {
			t.Errorf("id %q accepted", raw)
		}
	}
	for _, raw := range []string{"", "relative/home", "/home/u/../x", "/home/u/"} {
		if _, err := account.ParseHome(raw); err == nil {
			t.Errorf("home %q accepted", raw)
		}
	}
}

func FuzzParseID(f *testing.F) {
	f.Add("system")
	f.Add("41e5dad1-af99-4f5e-b97a-4a8d77e70307")
	f.Fuzz(func(t *testing.T, raw string) {
		if parsed, err := account.ParseID(raw); err == nil && parsed.String() != raw {
			t.Fatalf("round trip %q -> %q", raw, parsed)
		}
	})
}
