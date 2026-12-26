package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

type Policy struct {
	ID    string
	Name  string
	Table string
}

func (a *App) initDB() error {
	tx, err := a.db.Begin()

	if err != nil {
		return err
	}

	defer tx.Rollback()

	_, err = tx.Exec(`
        CREATE TABLE IF NOT EXISTS history(id INTEGER PRIMARY KEY AUTOINCREMENT,body BLOB NOT NULL);
        CREATE TABLE IF NOT EXISTS policies(id TEXT PRIMARY KEY, name TEXT UNIQUE COLLATE NOCASE, routing TEXT);
        INSERT OR IGNORE INTO policies VALUES('default','Personal','');
        CREATE TABLE IF NOT EXISTS demo_reservations(ip TEXT PRIMARY KEY);
        CREATE TABLE IF NOT EXISTS demo_devices(ip TEXT PRIMARY KEY, name TEXT, policy TEXT);
    `)

	if err != nil {
		return err
	}

	var n int

	if err = tx.QueryRow("SELECT count(*) FROM pragma_table_info('history') WHERE name='policy'").Scan(&n); err != nil {
		return err
	}

	if n == 0 {
		if _, err = tx.Exec("ALTER TABLE history ADD COLUMN policy TEXT NOT NULL DEFAULT 'default'"); err != nil {
			return err
		}
	}

	if a.router.base == "" {
		_, err = tx.Exec(`INSERT OR IGNORE INTO demo_devices VALUES ('192.168.1.21','Phone','default'),('192.168.1.35','Laptop',''),('192.168.1.42','TV','')`)

		if err != nil {
			return err
		}
	}

	if a.router.base == "" && os.Getenv("VPM_SAMPLE") == "1" {
		if err = seedDemo(tx); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (a *App) policies() ([]Policy, error) {
	rows, err := a.db.Query("SELECT id,name,routing FROM policies ORDER BY rowid")

	if err != nil {
		return nil, err
	}

	defer rows.Close()
	var result []Policy

	for rows.Next() {
		var p Policy

		if err = rows.Scan(&p.ID, &p.Name, &p.Table); err != nil {
			return nil, err
		}

		result = append(result, p)
	}

	return result, rows.Err()
}

func (a *App) editPolicy(p Policy, name string, create bool) error {
	name = strings.TrimSpace(name)

	if len(name) == 0 || len(name) > 80 || strings.ContainsAny(name, "\n\r\t") {
		return errors.New("invalid_name")
	}

	var id string
	err := a.db.QueryRow("SELECT id FROM policies WHERE name=? AND id!=?", name, p.ID).Scan(&id)

	if err == nil {
		return errors.New("invalid_name")
	}

	if err != sql.ErrNoRows {
		return err
	}

	if !create {
		_, err = a.db.Exec("UPDATE policies SET name=? WHERE id=?", name, p.ID)
		return err
	}

	tx, err := a.db.Begin()

	if err != nil {
		return err
	}

	defer tx.Rollback()

	if _, err = tx.Exec("INSERT INTO policies VALUES(?,?,?)", p.ID, name, p.Table); err != nil {
		return err
	}

	if a.router.base != "" {
		if err = a.router.scope(p.ID).provision(p.Table); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (a *App) history(id string) ([]State, error) {
	rows, e := a.db.Query("SELECT id, body FROM history WHERE policy=? ORDER BY id DESC LIMIT 20", id)

	if e != nil {
		return nil, e
	}

	defer rows.Close()
	h := []State{}

	for rows.Next() {
		var s State
		var b []byte
		var id int64

		if e = rows.Scan(&id, &b); e != nil {
			return nil, e
		}

		if e = json.Unmarshal(b, &s); e != nil {
			return nil, e
		}

		s.ID = id
		h = append(h, s)
	}

	return h, rows.Err()
}

func (a *App) markRefreshed(policy string, id int64) error {
	_, err := a.db.Exec(
		"UPDATE history SET body=json_set(body, '$.At', ?) WHERE id=? AND policy=?",
		time.Now().UTC().Format(time.RFC3339Nano), id, policy,
	)

	return err
}

func (a *App) persist(p Policy, s State, reason string, expected row, unchanged bool) error {
	s.At = time.Now()
	s.Reason = reason
	b, e := json.Marshal(s)

	if e != nil {
		return e
	}

	tx, e := a.db.Begin()

	if e != nil {
		return e
	}

	defer tx.Rollback()

	if _, e = tx.Exec("INSERT INTO history(body,policy) VALUES(?,?)", b, p.ID); e != nil {
		return e
	}

	if _, e = tx.Exec("DELETE FROM history WHERE policy=? AND id NOT IN (SELECT id FROM history WHERE policy=? ORDER BY id DESC LIMIT 20)", p.ID, p.ID); e != nil {
		return e
	}

	if !unchanged {
		if e = a.router.scope(p.ID).apply(s, expected, &a.progress); e != nil {
			return e
		}
	}

	delete(a.lastErr, p.ID)
	a.preview = nil

	if e = tx.Commit(); e != nil {
		return fmt.Errorf("history_failed: %w", e)
	}

	return nil
}
