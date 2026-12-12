package notify

import "time"

// The notify command runs inside the serve tick, so it gets this long.
const runWait = 10 * time.Second

const outputLimit = 64 << 10

// Notice is one mission state change, passed to the command as three arguments.
type Notice struct {
	Mission string
	State   string
	Note    string
}

type Command struct {
	program string
	args    []string
	env     []string
}
