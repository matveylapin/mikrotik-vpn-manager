package main

import (
	"database/sql"
	"encoding/json"
	"time"
)

// Only the isolated local demo opts into sample policies.
func seedDemo(tx *sql.Tx) error {
	var count int
	err := tx.QueryRow("SELECT (SELECT count(*) FROM policies)+(SELECT count(*) FROM history)").Scan(&count)

	if err != nil || count != 1 {
		return err
	}

	_, err = tx.Exec(`
    INSERT INTO policies VALUES ('work','Work','vpn-table'), ('media','Media','vpn-table');
    UPDATE demo_devices SET policy='work' WHERE ip='192.168.1.35';
    UPDATE demo_devices SET policy='media' WHERE ip='192.168.1.42';
    INSERT OR IGNORE INTO demo_devices VALUES
      ('192.168.1.50','Tablet','default'),
      ('192.168.1.61','Printer',''),
      ('192.168.1.80','NAS','');
 `)

	if err != nil {
		return err
	}

	for _, sample := range []struct {
		id  string
		cfg Config
	}{
		{"default", Config{Mode: "direct"}},
		{"default", Config{Mode: "split", Extra: "1.1.1.1\n8.8.8.8\n9.9.9.9"}},
		{"work", Config{Mode: "full"}},
	} {
		s, err := build(sample.cfg)

		if err != nil {
			return err
		}

		s.Reason = "manual"
		s.At = time.Now()
		body, err := json.Marshal(s)

		if err != nil {
			return err
		}

		if _, err = tx.Exec("INSERT INTO history(policy,body) VALUES(?,?)", sample.id, body); err != nil {
			return err
		}
	}

	return nil
}
