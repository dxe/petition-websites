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
	// StatusDuplicate marks a message that repeats one already sent from the
	// same person for the same campaign. It is recorded but never sent.
	StatusDuplicate = "DUPLICATE"
)

// InsertMessage queues a message for the worker to send.
//
// Keep this path to a single insert. Messages are stored as PENDING so that as
// much work as possible happens later in the worker, off the request path,
// which lets the service absorb spikes in traffic. Checks such as duplicate
// detection belong in the worker (see DuplicateTracker), not here.
func InsertMessage(db *sqlx.DB, message Message) error {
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
			'PENDING'
		)`,
		message,
	)
	if err != nil {
		return fmt.Errorf("insert: %w", err)
	}
	return nil
}

// DuplicateTracker decides, for one batch of messages being sent, which ones
// repeat a message already sent with the same campaign, email and name. Names
// match ignoring case and extra whitespace; emails ignoring case.
//
// Only SENT messages count, so a resubmission after a FAILED send still goes
// out. Messages sent earlier in the same batch count too, since their status is
// only written once the batch is done. Process a batch in ID order so the first
// submission is the one sent.
//
// Two workers sending identical messages in separate batches at the same moment
// can both send.
type DuplicateTracker struct {
	db   *sqlx.DB
	sent map[string]bool
}

func NewDuplicateTracker(db *sqlx.DB) *DuplicateTracker {
	return &DuplicateTracker{db: db, sent: map[string]bool{}}
}

// IsDuplicate reports whether message repeats one already sent. Messages for
// test campaigns are never duplicates.
func (t *DuplicateTracker) IsDuplicate(message Message) (bool, error) {
	if !dedupeApplies(message.Campaign.String) {
		return false, nil
	}
	if t.sent[duplicateKey(message)] {
		return true, nil
	}

	// Email is matched by the column's collation (case-insensitive by default
	// in MySQL) so the (campaign, email) index can be used; names are compared
	// in Go.
	var names []string
	err := t.db.Select(
		&names,
		`SELECT name
		FROM messages
		WHERE campaign = ?
			AND email = ?
			AND status = 'SENT'`,
		message.Campaign.String,
		message.Email,
	)
	if err != nil {
		return false, fmt.Errorf("check duplicate: %w", err)
	}
	return containsName(names, message.Name), nil
}

// MarkSent records that message was sent in this batch.
func (t *DuplicateTracker) MarkSent(message Message) {
	t.sent[duplicateKey(message)] = true
}

func duplicateKey(message Message) string {
	return message.Campaign.String + "\x00" + strings.ToLower(message.Email) + "\x00" + normalizeName(message.Name)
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
		`SELECT id, name, email, message, campaign FROM messages WHERE status = 'PENDING' ORDER BY id LIMIT 50 FOR UPDATE`,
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
