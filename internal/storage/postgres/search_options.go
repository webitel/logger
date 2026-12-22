package postgres

import (
	"strings"

	storageerrors "github.com/webitel/logger/internal/storage/errors"
)

const (
	invalidFieldsErrorID = "app.search.fields.invalid"
	invalidSortErrorID   = "app.search.sort.invalid"
)

// selectColumns maps requested field names to their select expressions.
func selectColumns(allowed map[string]string, fields []string) ([]string, error) {
	columns := make([]string, 0, len(fields))

	for _, field := range fields {
		column, ok := allowed[field]
		if !ok {
			return nil, storageerrors.NewDBBadRequestError(invalidFieldsErrorID, field)
		}

		columns = append(columns, column)
	}

	return columns, nil
}

// orderByClause maps a sort option in the "ORDER:field" form, as produced by
// model.ConvertSort, to an ORDER BY expression. It returns an empty string
// when the option has no such form.
func orderByClause(allowed map[string]string, sort string) (string, error) {
	order, field, ok := strings.Cut(sort, ":")
	if !ok {
		return "", nil
	}

	column, ok := allowed[field]
	if !ok {
		return "", storageerrors.NewDBBadRequestError(invalidSortErrorID, field)
	}

	return column + " " + order, nil
}
