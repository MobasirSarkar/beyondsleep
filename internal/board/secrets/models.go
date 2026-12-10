package secrets

type Finding struct {
	Rule string
	Line int
}

type Found struct{ Findings []Finding }
