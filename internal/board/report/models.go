package report

import "time"

type Document struct {
	Kind      string
	Slug      string
	Title     string
	Generated time.Time
	Filters   string
	Sections  []Section
}

type Section struct {
	Heading string
	Table   Table
}

type Table struct {
	Columns []Column
	Rows    [][]string
}

type Column struct {
	Key   string
	Label string
}

type File struct {
	Name        string
	ContentType string
	Body        []byte
}
