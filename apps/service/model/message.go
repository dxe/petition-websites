package model

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

type Message struct {
	ID          int            `db:"id"`
	SubmittedAt time.Time      `db:"submitted_at"`
	IPAddress   sql.NullString `db:"ip_address"`
	Name        string         `db:"name"`
	Email       string         `db:"email"`
	Phone       sql.NullString `db:"phone"`
	OutsideUS   bool           `db:"outside_us"`
	Zip         sql.NullString `db:"zip"`
	City        sql.NullString `db:"city"`
	Message     string         `db:"message"`
	Campaign    sql.NullString `db:"campaign"`
	Status      string         `db:"status"`
}

const (
	StatusPending = "PENDING"
	// StatusDuplicate marks a message that repeats an earlier one from the same
	// person for the same campaign. It is recorded but never sent.
	StatusDuplicate = "DUPLICATE"
)

// InsertMessage records a message. A message is a duplicate when the same
// email and name have already submitted one for the same campaign; duplicates
// are stored with StatusDuplicate so the worker does not send them. Returns
// whether the message was a duplicate.
//
// The check and the insert are not atomic, so two identical requests arriving
// at the same instant can both be sent.
func InsertMessage(db *sqlx.DB, message Message) (bool, error) {
	message.Status = StatusPending
	if dedupeApplies(message.Campaign.String) {
		duplicate, err := hasEarlierMessage(db, message)
		if err != nil {
			return false, fmt.Errorf("check duplicate: %w", err)
		}
		if duplicate {
			message.Status = StatusDuplicate
		}
	}

	_, err := db.NamedExec(
		`INSERT INTO messages (
			ip_address,
			name,
			email,
			phone,
			outside_us,
			zip,
			city,
			message,
			campaign,
			status
		) VALUES (
			:ip_address,
			:name,
			:email,
			:phone,
			:outside_us,
			:zip,
			:city,
			:message,
			:campaign,
			:status
		)`,
		message,
	)
	if err != nil {
		return false, fmt.Errorf("insert: %w", err)
	}
	return message.Status == StatusDuplicate, nil
}

// hasEarlierMessage reports whether a message with the same campaign, email
// and name is already queued or sent. FAILED messages are ignored so that a
// resubmission after a failed send still goes out, and DUPLICATE ones because
// they always sit behind an earlier match.
//
// Email is matched by the column's collation (case-insensitive by default in
// MySQL) so the (campaign, email) index can be used; names are compared in Go.
func hasEarlierMessage(db *sqlx.DB, message Message) (bool, error) {
	var names []string
	err := db.Select(
		&names,
		`SELECT name
		FROM messages
		WHERE campaign <=> ?
			AND email = ?
			AND status IN ('PENDING', 'IN_PROGRESS', 'SENT')`,
		message.Campaign,
		message.Email,
	)
	if err != nil {
		return false, err
	}
	return containsName(names, message.Name), nil
}

func containsName(names []string, name string) bool {
	want := normalizeName(name)
	for _, n := range names {
		if normalizeName(n) == want {
			return true
		}
	}
	return false
}

// normalizeName ignores case and extra whitespace so that "Jane  Doe " and
// "jane doe" count as the same signer.
func normalizeName(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

// dedupeApplies is false for test campaigns ("test", "test:<campaign>", or
// none), which are submitted repeatedly on purpose and only email the tech
// team.
func dedupeApplies(campaign string) bool {
	return campaign != "" && campaign != "test" && !strings.HasPrefix(campaign, "test:")
}

func GetMessagesToProcess(db *sqlx.DB) ([]Message, error) {
	tx, err := db.Beginx()
	if err != nil {
		return nil, fmt.Errorf("error beginning transaction: %v", err)
	}
	var messages []Message
	err = tx.Select(
		&messages,
		`SELECT id, name, email, message, campaign FROM messages WHERE status = 'PENDING' LIMIT 50 FOR UPDATE`,
	)
	if err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("error selecting messages: %v", err)
	}
	if len(messages) == 0 {
		tx.Rollback()
		return nil, nil
	}
	ids := make([]interface{}, len(messages))
	for i, message := range messages {
		ids[i] = message.ID
	}
	placeholders := make([]string, len(ids))
	for i := range placeholders {
		placeholders[i] = "?"
	}

	query := fmt.Sprintf("UPDATE messages SET status = 'IN_PROGRESS' WHERE id IN (%s)", strings.Join(placeholders, ","))
	_, err = tx.Exec(query, ids...)
	if err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("error updating message status to IN_PROGRESS: %v", err)
	}
	err = tx.Commit()
	if err != nil {
		return nil, fmt.Errorf("error committing transaction: %v", err)
	}
	return messages, err
}

func UpdateMessageStatus(db *sqlx.DB, ids []int, status string) error {
	if len(ids) == 0 {
		return nil
	}

	placeholders := make([]string, len(ids))
	for i := range placeholders {
		placeholders[i] = "?"
	}

	query := fmt.Sprintf("UPDATE messages SET status = ? WHERE id IN (%s)", strings.Join(placeholders, ","))

	args := make([]interface{}, len(ids)+1)
	args[0] = status
	for i, id := range ids {
		args[i+1] = id
	}

	_, err := db.Exec(query, args...)
	if err != nil {
		return fmt.Errorf("error updating message status: %v", err)
	}

	return err
}
