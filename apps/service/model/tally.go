package model

import "github.com/jmoiron/sqlx"

// GetTally counts the messages for a campaign, leaving out duplicates since
// they are never sent.
func GetTally(db *sqlx.DB, campaign string) (int, error) {
	var tally int
	err := db.Get(
		&tally,
		`SELECT count(*)
		FROM messages
		WHERE campaign = ?
			AND status <> ?`,
		campaign,
		StatusDuplicate,
	)
	if err != nil {
		return 0, err
	}
	return tally, nil
}
