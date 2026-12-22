package stream

const (
	KindAlive   = "alive"
	KindMission = "mission"
	KindFound   = "found"
	KindPush    = "push"
	KindMerge   = "merge"
)

const MaxLineBytes = 16 << 10

// Event is one line of the stream. ID is where to resume: ask for the events
// after it. An alive line carries the last ID again.
type Event struct {
	Kind    string `json:"kind"`
	ID      string `json:"id,omitzero"`
	At      string `json:"at"`
	Mission string `json:"mission,omitzero"`
	Repo    string `json:"repo,omitzero"`
	Branch  string `json:"branch,omitzero"`
	From    string `json:"from,omitzero"`
	To      string `json:"to,omitzero"`
	PR      int64  `json:"pr,omitzero"`
}
