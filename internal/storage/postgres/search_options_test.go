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
				stmt := buildSQL(t, q, &model.SearchOptions{Sort: model.ConvertSort("-" + field)})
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
		{"nested query", "(select 1)"},
		{"known field with suffix", "id:date"},
		{"empty field", ""},
	}

	for _, q := range listQueries() {
		for _, tt := range tests {
			t.Run(q.name+" "+tt.name, func(t *testing.T) {
				_, err := q.build(&model.SearchOptions{Fields: []string{"id", tt.value}})
				assertBadRequest(t, err, invalidFieldsErrorID)

				_, err = q.build(&model.SearchOptions{Sort: "ASC:" + tt.value})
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

func TestListQueryDefaultOrder(t *testing.T) {
	want := map[string]string{
		"log":           "",
		"config":        " ORDER BY object.name",
		"login attempt": "",
	}

	for _, q := range listQueries() {
		for _, sort := range []string{"", "-id"} {
			t.Run(q.name+" sort "+sort, func(t *testing.T) {
				stmt := buildSQL(t, q, &model.SearchOptions{Sort: sort})

				_, orderBy, _ := strings.Cut(stmt, " ORDER BY ")
				if orderBy != "" {
					orderBy = " ORDER BY " + strings.Split(orderBy, " OFFSET ")[0]
				}

				if orderBy != want[q.name] {
					t.Errorf("order = %q; want %q", orderBy, want[q.name])
				}
			})
		}
	}
}
