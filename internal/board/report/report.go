package report

import (
	"bytes"
	"encoding/csv"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"html/template"
	"strconv"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board/secrets"
)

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

func (d Document) Rows() int {
	total := 0
	for _, section := range d.Sections {
		total += len(section.Table.Rows)
	}
	return total
}

func (d Document) FileName(extension string) string {
	return d.Generated.Format(time.DateOnly) + "-" + d.Kind + "-" + d.Slug + "." + extension
}

func Markdown(d Document) (File, error) {
	var out strings.Builder
	out.WriteString("---\n")
	fmt.Fprintf(&out, "source: beyond\nkind: %s\ntitle: %s\ngenerated: %s\nfilters: %s\nrows: %d\n", d.Kind, yamlText(d.Title), d.Generated.UTC().Format(time.RFC3339), yamlText(d.Filters), d.Rows())
	out.WriteString("---\n\n# " + inline(d.Title) + "\n")
	for _, section := range d.Sections {
		out.WriteString("\n## " + inline(section.Heading) + "\n\n")
		if len(section.Table.Rows) == 0 {
			out.WriteString("No rows.\n")
			continue
		}
		labels := make([]string, len(section.Table.Columns))
		rule := make([]string, len(section.Table.Columns))
		for index, column := range section.Table.Columns {
			labels[index], rule[index] = cell(column.Label), "---"
		}
		out.WriteString("| " + strings.Join(labels, " | ") + " |\n|" + strings.Join(rule, "|") + "|\n")
		for _, row := range section.Table.Rows {
			cells := make([]string, len(row))
			for index, value := range row {
				cells[index] = cell(value)
			}
			out.WriteString("| " + strings.Join(cells, " | ") + " |\n")
		}
	}
	return checked(File{Name: d.FileName("md"), ContentType: "text/markdown; charset=utf-8", Body: []byte(out.String())})
}

var page = template.Must(template.New("report").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="generator" content="beyond">
<title>{{.Title}}</title>
<style>
body{font:14px/1.5 system-ui,sans-serif;color:#1c1f26;background:#fff;margin:32px auto;max-width:1100px;padding:0 16px}
h1{font-size:24px;margin:0 0 4px}h2{font-size:17px;margin:28px 0 8px}
.meta{color:#5b6170;font-size:13px}
table{border-collapse:collapse;width:100%;font-size:13px}
th,td{text-align:left;padding:6px 8px;border-bottom:1px solid #e3e5ea;vertical-align:top}
th{color:#5b6170;font-weight:600}
td{overflow-wrap:anywhere}
</style>
</head>
<body>
<h1>{{.Title}}</h1>
<p class="meta">{{.Kind}} report · generated {{.Generated}}{{if .Filters}} · filters {{.Filters}}{{end}} · {{.Rows}} rows</p>
{{range .Sections}}<h2>{{.Heading}}</h2>
{{if .Table.Rows}}<table>
<thead><tr>{{range .Table.Columns}}<th scope="col">{{.Label}}</th>{{end}}</tr></thead>
<tbody>{{range .Table.Rows}}<tr>{{range .}}<td>{{.}}</td>{{end}}</tr>{{end}}</tbody>
</table>{{else}}<p class="meta">No rows.</p>{{end}}
{{end}}</body>
</html>
`))

func HTML(d Document) (File, error) {
	var out bytes.Buffer
	view := struct {
		Document
		Generated string
		Rows      int
	}{Document: d, Generated: d.Generated.UTC().Format(time.RFC3339), Rows: d.Rows()}
	if err := page.Execute(&out, view); err != nil {
		return File{}, err
	}
	return checked(File{Name: d.FileName("html"), ContentType: "text/html; charset=utf-8", Body: out.Bytes()})
}

func CSV(name string, table Table) (File, error) {
	var out bytes.Buffer
	writer := csv.NewWriter(&out)
	header := make([]string, len(table.Columns))
	for index, column := range table.Columns {
		header[index] = column.Key
	}
	if err := writer.Write(header); err != nil {
		return File{}, err
	}
	for _, row := range table.Rows {
		safe := make([]string, len(row))
		for index, value := range row {
			safe[index] = spreadsheetSafe(value)
		}
		if err := writer.Write(safe); err != nil {
			return File{}, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return File{}, err
	}
	return checked(File{Name: name + ".csv", ContentType: "text/csv; charset=utf-8", Body: out.Bytes()})
}

func JSON(name, entity string, generated time.Time, filters string, table Table) (File, error) {
	rows := make([]jsontext.Value, 0, len(table.Rows))
	for _, row := range table.Rows {
		var object bytes.Buffer
		encoder := jsontext.NewEncoder(&object)
		if err := encoder.WriteToken(jsontext.BeginObject); err != nil {
			return File{}, err
		}
		for index, column := range table.Columns {
			if err := encoder.WriteToken(jsontext.String(column.Key)); err != nil {
				return File{}, err
			}
			if err := encoder.WriteToken(jsontext.String(row[index])); err != nil {
				return File{}, err
			}
		}
		if err := encoder.WriteToken(jsontext.EndObject); err != nil {
			return File{}, err
		}
		rows = append(rows, jsontext.Value(bytes.TrimSpace(object.Bytes())))
	}
	body, err := json.Marshal(struct {
		Entity    string           `json:"entity"`
		Generated string           `json:"generated"`
		Filters   string           `json:"filters"`
		Count     int              `json:"count"`
		Rows      []jsontext.Value `json:"rows"`
	}{entity, generated.UTC().Format(time.RFC3339), filters, len(rows), rows}, jsontext.WithIndent("  "))
	if err != nil {
		return File{}, err
	}
	return checked(File{Name: name + ".json", ContentType: "application/json", Body: append(body, '\n')})
}

func checked(file File) (File, error) {
	if err := secrets.Check(string(file.Body)); err != nil {
		return File{}, err
	}
	return file, nil
}

func cell(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, "|", "\\|")
	return strings.Join(strings.Fields(strings.ReplaceAll(value, "\n", " ")), " ")
}

func inline(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func yamlText(value string) string {
	return strconv.Quote(inline(value))
}

func spreadsheetSafe(value string) string {
	if value == "" {
		return value
	}
	if _, err := strconv.ParseFloat(value, 64); err == nil {
		return value
	}
	switch value[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + value
	}
	return value
}
