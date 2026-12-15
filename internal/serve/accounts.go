package serve

import (
	"context"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/account"
	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

// refreshAccounts reads Orca's Claude accounts every few minutes, so a switch
// in Orca reaches the next run. If Orca cannot answer, the last list stays.
func (s *Server) refreshAccounts(ctx context.Context, now time.Time) {
	if watching, isWatching := s.deps.Watching.(WatchingIn); isWatching && now.Sub(s.accounts.listed) >= accountsEvery {
		list, err := watching.Viewer.ClaudeAccounts(ctx)
		if err != nil {
			s.deps.Logger.Warn("list Claude accounts; keeping the last list", "err", err)
		} else {
			s.accounts.list, s.accounts.listed = list, now
			s.logAccounts(list)
		}
	}
	rests, err := s.deps.Store.AccountRests(ctx)
	if err != nil {
		s.deps.Logger.Warn("read account rests; keeping the last ones", "err", err)
		return
	}
	s.accounts.rests = rests
}

func (s *Server) logAccounts(list account.List) {
	names := make([]string, 0, len(list))
	for _, each := range list {
		names = append(names, each.ID.String())
	}
	if joined := strings.Join(names, ","); joined != s.accounts.logged {
		s.accounts.logged = joined
		s.deps.Logger.Info("Claude accounts, in the order runs use them", "accounts", joined)
	}
}

func (s *Server) choose(now time.Time) account.Choice {
	return account.Pick(s.accounts.list, s.accounts.rests, now)
}

// noAccountFree means every account is at its usage limit, so no run can start.
func (s *Server) noAccountFree(now time.Time) bool {
	_, allResting := s.choose(now).(account.AllResting)
	return allResting
}

// restAccounts records the accounts whose runs stopped on a usage limit, so
// the next runs use another account until the limit lifts.
func (s *Server) restAccounts(ctx context.Context, completed map[id.Mission]finishedRun) {
	var batch sqlite.Batch
	for _, done := range completed {
		limited, isLimited := done.usage.(claude.UsageLimitReached)
		used, hasAccount := done.account.(account.Use)
		if !isLimited || !hasAccount {
			continue
		}
		batch.Rests = append(batch.Rests, account.Rest{Account: used.Account.ID, Until: limited.Until})
		if s.accounts.rests == nil {
			s.accounts.rests = account.Rests{}
		}
		if limited.Until.After(s.accounts.rests[used.Account.ID]) {
			s.accounts.rests[used.Account.ID] = limited.Until
		}
		s.deps.Logger.Warn("Claude account hit its usage limit", "account", used.Account.ID.String(), "until", limited.Until)
	}
	if len(batch.Rests) == 0 {
		return
	}
	if err := s.deps.Store.Commit(ctx, batch); err != nil {
		s.deps.Logger.Error("record account rests", "err", err)
	}
}

// accountEnv points Claude at the chosen account's login. With no account
// chosen, Claude keeps the login of serve's own environment.
func accountEnv(choice account.Choice) []string {
	if used, isUse := choice.(account.Use); isUse {
		return []string{"CLAUDE_CONFIG_DIR=" + used.Account.Home.String()}
	}
	return nil
}

func (s *Server) homeOf(choice account.Choice) string {
	if used, isUse := choice.(account.Use); isUse {
		return used.Account.Home.String()
	}
	return s.deps.ClaudeHome
}

func (s *Server) usageCheckFor(start pendingStart, began time.Time) usageCheck {
	home := s.homeOf(start.account)
	if home == "" {
		return usageCheck{}
	}
	dir := s.deps.Worktrees.Dir(start.mission.File.Slug)
	return usageCheck{path: claude.TranscriptPath(home, dir, start.session), began: began}
}

func (s *Server) usageOf(check usageCheck) claude.Usage {
	if check.path == "" {
		return claude.UsageLeft{}
	}
	usage, err := claude.ReadUsage(check.path, check.began)
	if err != nil {
		s.deps.Logger.Warn("read the run's transcript for a usage limit", "path", check.path, "err", err)
		return claude.UsageLeft{}
	}
	return usage
}
