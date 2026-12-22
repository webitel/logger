package postgres

import (
	"github.com/webitel/webitel-go-kit/pkg/sqlkit/order"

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

// orderBy resolves a sort option to an ORDER BY expression. It returns an empty
// string when neither the option nor the sorter defaults set an order.
func orderBy(sorter *order.Sorter, sort string) (string, error) {
	clause, err := sorter.SQL([]string{sort})
	if err != nil {
		return "", storageerrors.NewDBBadRequestError(invalidSortErrorID, sort)
	}

	return clause, nil
}
