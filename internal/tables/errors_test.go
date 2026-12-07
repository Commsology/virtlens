package tables_test

import (
	"errors"

	"github.com/neil1taylor/virtlens/internal/tables"
)

func asQueryError(err error, target **tables.QueryError) bool { return errors.As(err, target) }
