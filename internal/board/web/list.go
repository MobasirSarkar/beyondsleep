package web

import (
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board/query"
	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
)

type list[T any] struct {
	entity  query.Entity[T]
	path    string
	search  string
	columns []column[T]
	href    func(T) string
	empty   ui.EmptyState
}

type column[T any] struct {
	label  string
	sort   string
	align  ui.Align
	mobile ui.Visibility
	cell   func(T) ui.Component
}

type listView[T any] struct {
	Query  query.Query
	Page   query.Page[T]
	Filter ui.Component
	Table  ui.Table
}

func (l list[T]) build(rows []T, values url.Values) (listView[T], error) {
	q, err := query.Parse(l.entity, values)
	if err != nil {
		return listView[T]{}, err
	}
	page := query.Run(l.entity, rows, q)
	view := listView[T]{Query: q, Page: page}
	view.Filter = ui.Card{Body: []ui.Component{l.filterBar(rows, q), l.activeFilters(q)}, Flush: ui.Padded{}}
	view.Table = ui.Table{Caption: l.entity.Name, Empty: l.empty, Pager: l.pager(q, page)}
	for _, col := range l.columns {
		view.Table.Columns = append(view.Table.Columns, ui.Column{Label: col.label, Align: col.align, Sort: l.sortHeader(q, col.sort), Mobile: col.mobile})
	}
	for _, row := range page.Rows {
		cells := make([]ui.Component, 0, len(l.columns))
		for _, col := range l.columns {
			cells = append(cells, col.cell(row))
		}
		view.Table.Rows = append(view.Table.Rows, ui.Row{Href: l.href(row), Cells: cells})
	}
	return view, nil
}

func (l list[T]) filterBar(rows []T, q query.Query) ui.FilterBar {
	facets := query.Facets(l.entity, rows)
	bar := ui.FilterBar{Action: l.path, Search: ui.SearchBox{Name: "q", Value: q.Search, Placeholder: l.search, Label: l.search}, Keep: hidden(q, viewSettings)}
	for _, field := range l.entity.Fields {
		group := ui.FilterGroup{Key: field.Key, Label: field.Label}
		match, active := matchOf(q, field.Key)
		if active {
			group.Active = 1
		}
		switch field.Kind.(type) {
		case query.TextKind:
			continue
		case query.EnumKind:
			chosen, _ := match.(query.AnyOf)
			options := []ui.Option{}
			for _, facet := range facets[field.Key] {
				checked := ui.Checked(ui.Off{})
				if slices.Contains(chosen.Values, facet.Value) {
					checked = ui.On{}
				}
				options = append(options, ui.Option{Value: facet.Value, Label: facet.Value, Count: facet.Count, Checked: checked})
			}
			if len(options) == 0 {
				continue
			}
			group.Active = len(chosen.Values)
			group.Input = ui.Choices{Options: options}
		case query.DateKind:
			days, _ := match.(query.DayRange)
			group.Input = ui.DayRange{From: dayText(days.From), To: dayText(days.To)}
		case query.NumberKind:
			numbers, _ := match.(query.NumberRange)
			group.Input = ui.NumberRange{Min: numberText(numbers.Min), Max: numberText(numbers.Max)}
		}
		bar.Groups = append(bar.Groups, group)
	}
	return bar
}

func (l list[T]) activeFilters(q query.Query) ui.ActiveFilters {
	active := ui.ActiveFilters{Clear: l.path}
	if q.Search != "" {
		without := q
		without.Search, without.Page = "", 1
		active.Chips = append(active.Chips, ui.Link{Label: "Search: " + q.Search, Href: l.link(without)})
	}
	for index, filter := range q.Filters {
		without := q
		without.Filters, without.Page = slices.Delete(slices.Clone(q.Filters), index, index+1), 1
		active.Chips = append(active.Chips, ui.Link{Label: l.labelOf(filter.Key) + ": " + describe(filter.Match), Href: l.link(without)})
	}
	return active
}

func (l list[T]) sortHeader(q query.Query, key string) ui.ColumnSort {
	if key == "" {
		return ui.NotSortable{}
	}
	next := q
	next.Page = 1
	state := ui.SortState(ui.Unsorted{})
	next.Sort = query.ByField{Key: key, Direction: query.Ascending{}}
	if by, isField := q.Sort.(query.ByField); isField && by.Key == key {
		if _, ascending := by.Direction.(query.Ascending); ascending {
			state = ui.SortedUp{}
			next.Sort = query.ByField{Key: key, Direction: query.Descending{}}
		} else {
			state = ui.SortedDown{}
			next.Sort = query.NewestFirst{}
		}
	}
	return ui.Sortable{Href: l.link(next), State: state}
}

func (l list[T]) pager(q query.Query, page query.Page[T]) ui.Pager {
	pager := ui.Pager{
		First: page.First, Last: page.First + len(page.Rows) - 1, Total: page.Total, Size: page.Size, Sizes: query.Sizes,
		Action: l.path, Keep: hidden(q, allButPaging), Prev: ui.NoLink{}, Next: ui.NoLink{},
	}
	at := func(number int) string {
		moved := q
		moved.Page = number
		return l.link(moved)
	}
	if page.Page > 1 {
		pager.Prev = ui.WithLink{Link: ui.Link{Label: "Previous page", Href: at(page.Page - 1)}}
	}
	if page.Page < page.Pages {
		pager.Next = ui.WithLink{Link: ui.Link{Label: "Next page", Href: at(page.Page + 1)}}
	}
	last := 0
	for _, number := range pageWindow(page.Page, page.Pages) {
		if number > last+1 {
			pager.Numbers = append(pager.Numbers, ui.PageNumber{Current: ui.Gap{}})
		}
		current := ui.Current(ui.NotCurrent{})
		if number == page.Page {
			current = ui.IsCurrent{}
		}
		pager.Numbers = append(pager.Numbers, ui.PageNumber{Label: strconv.Itoa(number), Href: at(number), Current: current})
		last = number
	}
	return pager
}

func (l list[T]) link(q query.Query) string {
	encoded := q.Encode().Encode()
	if encoded == "" {
		return l.path
	}
	return l.path + "?" + encoded
}

func (l list[T]) labelOf(key string) string {
	for _, field := range l.entity.Fields {
		if field.Key == key {
			return field.Label
		}
	}
	return key
}

func pageWindow(current, pages int) []int {
	var numbers []int
	for number := 1; number <= pages; number++ {
		if number == 1 || number == pages || (number >= current-1 && number <= current+1) {
			numbers = append(numbers, number)
		}
	}
	return numbers
}

func hidden(q query.Query, wanted func(key string) bool) []ui.Hidden {
	values := q.Encode()
	var fields []ui.Hidden
	for _, key := range slices.Sorted(maps.Keys(values)) {
		if !wanted(key) {
			continue
		}
		for _, value := range values[key] {
			fields = append(fields, ui.Hidden{Name: key, Value: value})
		}
	}
	return fields
}

func viewSettings(key string) bool { return key == "sort" || key == "size" }

func allButPaging(key string) bool { return key != "size" && key != "page" }

func matchOf(q query.Query, key string) (query.Match, bool) {
	for _, filter := range q.Filters {
		if filter.Key == key {
			return filter.Match, true
		}
	}
	return nil, false
}

func describe(match query.Match) string {
	switch m := match.(type) {
	case query.AnyOf:
		return strings.Join(m.Values, ", ")
	case query.Contains:
		return m.Text
	case query.DayRange:
		return rangeText(dayText(m.From), dayText(m.To))
	case query.NumberRange:
		return rangeText(numberText(m.Min), numberText(m.Max))
	}
	return ""
}

func rangeText(low, high string) string {
	switch {
	case low != "" && high != "":
		return low + " to " + high
	case low != "":
		return "from " + low
	}
	return "up to " + high
}

func dayText(bound query.Bound[time.Time]) string {
	if day, isSet := bound.Value(); isSet {
		return day.Format(time.DateOnly)
	}
	return ""
}

func numberText(bound query.Bound[int64]) string {
	if number, isSet := bound.Value(); isSet {
		return strconv.FormatInt(number, 10)
	}
	return ""
}
