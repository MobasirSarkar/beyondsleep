package account

import "time"

// System is the provider's own sign-in, outside Orca's managed accounts.
const systemText = "system"

// ID names one Claude account the way Orca does: a managed account's UUID, or system.
type ID struct{ text string }

// Home is a Claude config folder: the CLAUDE_CONFIG_DIR that selects an account's login.
type Home struct{ path string }

type Account struct {
	ID   ID
	Home Home
}

// List holds the accounts in the order to try them: the one Orca has selected first.
type List []Account

// Rest says an account has no usage left until a time.
type Rest struct {
	Account ID
	Until   time.Time
}

type Rests map[ID]time.Time

//sumtype:decl
type Choice interface{ isChoice() }

type Use struct{ Account Account }

// AllResting means every account is at its usage limit; the earliest lifts at Until.
type AllResting struct{ Until time.Time }

// NoAccounts means the list is empty, so runs keep the engine's own login.
type NoAccounts struct{}

type ParseError struct {
	Field string
	Value string
}
