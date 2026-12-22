package postgres

import (
	"errors"
	"strings"
	"testing"

	sq "github.com/Masterminds/squirrel"

	"github.com/webitel/logger/internal/model"
	storageerrors "github.com/webitel/logger/internal/storage/errors"
)

type listQuery struct {
	name   string
	build  func(opt *model.SearchOptions) (sq.SelectBuilder, error)
	fields map[string]string
	sort   map[string]string
}

func listQueries() []listQuery {
	return []listQuery{
		{
			name:   "log",
			build:  (&Log{}).GetQueryBaseFromSearchOptions,
			fields: logFieldsSelectMap,
			sort:   logFieldsSortMap,
		},
		{
			name: "config",
			build: func(opt *model.SearchOptions) (sq.SelectBuilder, error) {
				return (&Config{}).GetQueryBaseFromSearchOptions(opt, nil)
			},
			fields: configFieldsSelectMap,
			sort:   configFieldsSortMap,
		},
		{
			name:   "login attempt",
			build:  (&LoginAttemptStore{}).GetQueryBaseFromSearchOptions,
			fields: loginAttemptSelectMap,
			sort:   loginAttemptFilterMap,
		},
	}
}

func buildSQL(t *testing.T, q listQuery, opt *model.SearchOptions) string {
	t.Helper()

	base, err := q.build(opt)
	if err != nil {
		t.Fatalf("build(%+v) error = %v; want nil", *opt, err)
	}

	stmt, _, err := base.ToSql()
	if err != nil {
		t.Fatalf("ToSql(%+v) error = %v; want nil", *opt, err)
	}

	return stmt
}

func TestListQueryAcceptsKnownColumns(t *testing.T) {
	for _, q := range listQueries() {
		t.Run(q.name, func(t *testing.T) {
			for field, column := range q.fields {
				stmt := buildSQL(t, q, &model.SearchOptions{Fields: []string{field}})
				if want := "SELECT " + column + " FROM"; !strings.Contains(stmt, want) {
					t.Errorf("fields %q: got %q; want %q in it", field, stmt, want)
				}
			}

			for field, column := range q.sort {
				stmt := buildSQL(t, q, &model.SearchOptions{Sort: "-" + field})
				if want := " ORDER BY " + column + " DESC"; !strings.Contains(stmt, want) {
					t.Errorf("sort %q: got %q; want %q in it", field, stmt, want)
				}
			}
		})
	}
}

func TestListQueryRejectsUnknownColumns(t *testing.T) {
	tests := []struct {
		name  string
		value string
	}{
		{"unknown field", "unknown"},
		{"column expression", "log.id"},
		{"different case", "ID"},
		{"list of fields", "id,date"},
		{"expression", "lower(action)"},
		{"known field with suffix", "id:date"},
	}

	for _, q := range listQueries() {
		for _, tt := range tests {
			t.Run(q.name+" "+tt.name, func(t *testing.T) {
				_, err := q.build(&model.SearchOptions{Fields: []string{"id", tt.value}})
				assertBadRequest(t, err, invalidFieldsErrorID)

				_, err = q.build(&model.SearchOptions{Sort: "-" + tt.value})
				assertBadRequest(t, err, invalidSortErrorID)
			})
		}
	}
}

func assertBadRequest(t *testing.T, err error, wantID string) {
	t.Helper()

	var badRequest *storageerrors.DBBadRequestError
	if !errors.As(err, &badRequest) {
		t.Fatalf("error = %v; want DBBadRequestError", err)
	}

	if badRequest.ID != wantID {
		t.Errorf("error ID = %q; want %q", badRequest.ID, wantID)
	}
}

func TestListQueryOrder(t *testing.T) {
	tests := []struct {
		name  string
		query int
		sort  string
		want  string
	}{
		{"log default", 0, "", ""},
		{"log ascending without prefix", 0, "date", "log.date ASC"},
		{"log ascending", 0, "+date", "log.date ASC"},
		{"log descending", 0, "-id", "log.id DESC"},
		{"config default", 1, "", "object.name ASC"},
		{"config descending", 1, "-storage", "storage.name DESC"},
		{"login attempt default", 2, "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stmt := buildSQL(t, listQueries()[tt.query], &model.SearchOptions{Sort: tt.sort})

			_, got, _ := strings.Cut(stmt, " ORDER BY ")
			got, _, _ = strings.Cut(got, " OFFSET ")

			if got != tt.want {
				t.Errorf("order = %q; want %q", got, tt.want)
			}
		})
	}
}
