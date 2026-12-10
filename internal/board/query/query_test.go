package query_test

import (
	"cmp"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board/query"
)

type item struct {
	id     int
	title  string
	status string
	found  time.Time
	known  int
	lives  int64
}

var items = query.Entity[item]{
	Name: "items",
	Fields: []query.Field[item]{
		{Key: "title", Label: "Title", Kind: query.TextKind{}, Get: func(i item) query.Value { return query.Text{Text: i.title} }},
		{Key: "status", Label: "Status", Kind: query.EnumKind{}, Get: func(i item) query.Value { return query.Text{Text: i.status} }},
		{Key: "found", Label: "Found", Kind: query.DateKind{}, Get: func(i item) query.Value {
			if i.known == 0 {
				return query.Missing{}
			}
			return query.Day{Day: i.found}
		}},
		{Key: "lives", Label: "Lives", Kind: query.NumberKind{}, Get: func(i item) query.Value { return query.Number{Number: i.lives} }},
	},
	Newest: func(a, b item) int { return cmp.Or(b.found.Compare(a.found), b.id-a.id) },
}

func TestPagesCoverEveryMatchOnceInOrder(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for round := range 300 {
		rows := randomRows(random, random.IntN(120))
		values := randomQuery(random)
		q, err := query.Parse(items, values)
		if err != nil {
			t.Fatalf("round %d: %v: %v", round, values, err)
		}
		var all []item
		first := query.Run(items, rows, q)
		for page := 1; page <= first.Pages; page++ {
			q.Page = page
			got := query.Run(items, rows, q)
			if got.Total != first.Total || got.Page != page {
				t.Fatalf("round %d page %d: total %d page %d", round, page, got.Total, got.Page)
			}
			all = append(all, got.Rows...)
		}
		want := slices.Clone(rows)
		want = slices.DeleteFunc(want, func(row item) bool { return !matchesByHand(row, values) })
		if len(all) != len(want) {
			t.Fatalf("round %d %v: pages hold %d rows, %d match", round, values, len(all), len(want))
		}
		seen := map[int]struct{}{}
		for _, row := range all {
			if _, twice := seen[row.id]; twice {
				t.Fatalf("round %d: row %d on two pages", round, row.id)
			}
			seen[row.id] = struct{}{}
		}
		if values.Get("sort") == "" && !slices.IsSortedFunc(all, items.Newest) {
			t.Fatalf("round %d: default order must be newest first", round)
		}
	}
}

func TestQueryRoundTripsThroughTheURL(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	for range 300 {
		values := randomQuery(random)
		q, err := query.Parse(items, values)
		if err != nil {
			t.Fatal(err)
		}
		again, err := query.Parse(items, q.Encode())
		if err != nil || !reflect.DeepEqual(again, q) {
			t.Fatalf("%v: %#v then %#v (%v)", values, q, again, err)
		}
	}
}

func TestBadQueriesAreRefusedWithTheirKey(t *testing.T) {
	for raw, key := range map[string]string{
		"nope=1": "nope", "size=7": "size", "page=0": "page", "sort=-nope": "sort",
		"found.from=yesterday": "found.from", "found.at=2026-01-01": "found.at", "lives.min=x": "lives.min", "title.from=a": "title.from",
	} {
		values, _ := url.ParseQuery(raw)
		_, err := query.Parse(items, values)
		if queryErr, typed := errors.AsType[*query.Error](err); !typed || queryErr.Key != key {
			t.Errorf("%s: got %v, want an error for %s", raw, err, key)
		}
	}
}

func TestMissingValuesSortLastBothWays(t *testing.T) {
	rows := []item{{id: 1, known: 1, found: day(1)}, {id: 2}, {id: 3, known: 1, found: day(3)}}
	for _, sort := range []string{"found", "-found"} {
		q, _ := query.Parse(items, url.Values{"sort": {sort}})
		got := query.Run(items, rows, q).Rows
		if got[2].id != 2 {
			t.Errorf("%s: missing date must sort last, got %v", sort, got)
		}
	}
}

func TestFacetsCountEnumValues(t *testing.T) {
	rows := []item{{status: "open"}, {status: "fixed"}, {status: "open"}}
	want := []query.Facet{{Value: "open", Count: 2}, {Value: "fixed", Count: 1}}
	if got := query.Facets(items, rows)["status"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func randomRows(random *rand.Rand, count int) []item {
	rows := make([]item, count)
	for index := range rows {
		rows[index] = item{
			id: index, title: []string{"Alpha bug", "beta crash", "Gamma"}[random.IntN(3)], status: []string{"open", "fixed", "in progress"}[random.IntN(3)],
			found: day(random.IntN(30)), known: random.IntN(4), lives: random.Int64N(4),
		}
	}
	return rows
}

func randomQuery(random *rand.Rand) url.Values {
	values := url.Values{}
	if random.IntN(3) == 0 {
		values.Set("q", []string{"alpha", "CRASH", "a"}[random.IntN(3)])
	}
	if random.IntN(2) == 0 {
		values["status"] = []string{"open", "fixed", "in progress"}[:1+random.IntN(3)]
	}
	if random.IntN(3) == 0 {
		values.Set("found.from", day(random.IntN(30)).Format(time.DateOnly))
	}
	if random.IntN(3) == 0 {
		values.Set("found.to", day(random.IntN(30)).Format(time.DateOnly))
	}
	if random.IntN(3) == 0 {
		values.Set("lives.min", fmt.Sprint(random.IntN(4)))
	}
	if random.IntN(3) == 0 {
		values.Set("sort", []string{"title", "-title", "lives", "-found"}[random.IntN(4)])
	}
	values.Set("size", fmt.Sprint(query.Sizes[random.IntN(len(query.Sizes))]))
	if random.IntN(2) == 0 {
		values.Set("page", fmt.Sprint(1+random.IntN(5)))
	}
	return values
}

func matchesByHand(row item, values url.Values) bool {
	if needle := strings.ToLower(values.Get("q")); needle != "" && !strings.Contains(strings.ToLower(row.title+" "+row.status), needle) {
		if !strings.Contains(strings.ToLower(row.title), needle) && !strings.Contains(strings.ToLower(row.status), needle) {
			return false
		}
	}
	if statuses := values["status"]; len(statuses) > 0 && !slices.Contains(statuses, row.status) {
		return false
	}
	for edge, check := range map[string]func(time.Time) bool{
		"found.from": func(bound time.Time) bool { return !row.found.Before(bound) },
		"found.to":   func(bound time.Time) bool { return !row.found.After(bound) },
	} {
		if raw := values.Get(edge); raw != "" {
			bound, _ := time.Parse(time.DateOnly, raw)
			if row.known == 0 || !check(bound) {
				return false
			}
		}
	}
	if raw := values.Get("lives.min"); raw != "" && fmt.Sprint(row.lives) < raw {
		return false
	}
	return true
}

func day(offset int) time.Time {
	return time.Date(2026, 11, 1+offset, 0, 0, 0, 0, time.UTC)
}
