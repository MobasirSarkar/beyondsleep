package status

const Version = 1

type Snapshot struct {
	Version     int          `json:"version"`
	GeneratedAt string       `json:"generated_at"`
	Zone        string       `json:"zone"`
	NightStarts string       `json:"night_starts"`
	Missions    []Mission    `json:"missions"`
	Events      []Event      `json:"events"`
	Page        Page         `json:"page"`
	Series      Series       `json:"series"`
	Corrupt     []CorruptRow `json:"corrupt"`
}

type Mission struct {
	ID         string   `json:"id"`
	Slug       string   `json:"slug"`
	Title      string   `json:"title"`
	Repo       string   `json:"repo"`
	RepoName   string   `json:"repo_full_name,omitzero"`
	State      State    `json:"state"`
	LivesLeft  int64    `json:"lives_left"`
	LivesStart int64    `json:"lives_start"`
	Deadline   string   `json:"deadline"`
	DoneWhen   []string `json:"done_when"`
	Bosses     []string `json:"bosses"`
	Run        *Run     `json:"run,omitzero"`
	BugReport  string   `json:"bug_report,omitzero"`
}

type State struct {
	Name    string   `json:"name"`
	Session string   `json:"session,omitzero"`
	Since   string   `json:"since,omitzero"`
	PR      int64    `json:"pr,omitzero"`
	PRURL   string   `json:"pr_url,omitzero"`
	Head    string   `json:"head,omitzero"`
	Unmet   []string `json:"unmet,omitzero"`
	Reason  string   `json:"reason,omitzero"`
	Request string   `json:"request,omitzero"`
	At      string   `json:"at,omitzero"`
}

type Run struct {
	ID      string `json:"id"`
	Session string `json:"session"`
	Kind    string `json:"kind"`
	Slot    int64  `json:"slot,omitzero"`
	Started string `json:"started_at"`
}

type Event struct {
	ID        string `json:"id"`
	Mission   string `json:"mission"`
	At        string `json:"at"`
	From      string `json:"from"`
	To        State  `json:"to"`
	LivesLeft *int64 `json:"lives_left,omitzero"`
	Cause     Cause  `json:"cause"`
}

type Cause struct {
	Kind    string   `json:"kind"`
	Session string   `json:"session,omitzero"`
	Outcome string   `json:"outcome,omitzero"`
	Request string   `json:"request,omitzero"`
	PR      int64    `json:"pr,omitzero"`
	Head    string   `json:"head,omitzero"`
	Checks  []string `json:"checks,omitzero"`
	LogTail string   `json:"log_tail,omitzero"`
	Goals   []Goal   `json:"goals,omitzero"`
}

type Goal struct {
	Goal     string `json:"goal"`
	Result   string `json:"result"`
	Evidence string `json:"evidence"`
}

type Page struct {
	Next  string `json:"next"`
	State string `json:"state"`
}

type Series struct {
	Nights []Night `json:"nights"`
	Hours  []Hour  `json:"hours"`
}

type Night struct {
	Starts    string `json:"starts"`
	Clears    int    `json:"clears"`
	Stuck     int    `json:"stuck"`
	Failed    int    `json:"failed"`
	LivesLost int64  `json:"lives_lost"`
}

type Hour struct {
	Starts            string  `json:"starts"`
	PlayerMinutes     float64 `json:"player_minutes"`
	CheckpointMinutes float64 `json:"checkpoint_minutes"`
}

type CorruptRow struct {
	Table string `json:"table"`
	Row   string `json:"row"`
	Error string `json:"error"`
}
