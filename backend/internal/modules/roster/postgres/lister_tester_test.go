package postgres

import "golang-core/backend/internal/modules/roster"

var _ roster.AssignmentLister = (*Repository)(nil)
