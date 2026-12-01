package main

import (
	"log"

	"github.com/dxe/service/config"
	"github.com/dxe/service/migrations"
	"github.com/jmoiron/sqlx"
)

// getDb connects to the database and brings its schema up to date. The
// database itself must already exist.
func getDb() *sqlx.DB {
	db, err := sqlx.Connect("mysql", config.Dsn)
	if err != nil {
		log.Fatalf("Error connecting to database: %v", err)
	}

	if err := migrations.Apply(db.DB); err != nil {
		log.Fatalf("Error migrating database: %v", err)
	}

	return db
}
