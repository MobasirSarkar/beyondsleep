package dirusers

const (
	procRoot     = "/proc"
	commandBytes = 120
)

// Proc scans the processes of this machine.
type Proc struct{}

//sumtype:decl
type Use interface{ isUse() }

type Unused struct{}

type UsedBy struct {
	PID     int
	Command string
}

type ScanError struct {
	Dir string
	Err error
}

var shells = map[string]struct{}{"bash": {}, "zsh": {}, "sh": {}, "dash": {}, "fish": {}}
