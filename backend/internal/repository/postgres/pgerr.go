package postgres

import "github.com/lib/pq"

const pgUniqueViolation = "23505"

// isUniqueViolation reports whether err is a Postgres unique constraint
// violation (PRD.md §3 decision #10: detect via *pq.Error, not
// check-then-insert).
func isUniqueViolation(err error) bool {
	pqErr, ok := err.(*pq.Error)
	return ok && pqErr.Code == pgUniqueViolation
}
