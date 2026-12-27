package managedhost

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

func qualifyDatabase(ctx context.Context, tx *sql.Tx, catalog map[definitionKey]*approvedVersion) error {
	stored, err := verifyStoredVersions(ctx, tx, catalog)
	if err != nil {
		return fmt.Errorf("definition inventory: %w", err)
	}
	if err := verifyRetainedState(ctx, tx, stored); err != nil {
		return fmt.Errorf("retained state: %w", err)
	}
	keys := slices.SortedFunc(maps.Keys(catalog), func(left, right definitionKey) int {
		if order := strings.Compare(left.id, right.id); order != 0 {
			return order
		}
		return strings.Compare(string(left.version), string(right.version))
	})
	var missing []*approvedVersion
	for _, key := range keys {
		if stored[key] == nil {
			missing = append(missing, catalog[key])
		}
	}
	if err := registerMissing(ctx, tx, missing); err != nil {
		return fmt.Errorf("version registration: %w", err)
	}
	return nil
}

func verifyStoredVersions(ctx context.Context, tx *sql.Tx, catalog map[definitionKey]*approvedVersion) (map[definitionKey]*approvedVersion, error) {
	stored := make(map[definitionKey]*approvedVersion)
	err := readRows(ctx, tx, `
		SELECT id, version, namespace, CAST(definition AS BLOB), typeof(definition), registered_at
		FROM workflow_definitions ORDER BY id, version`, func(row *sql.Rows) error {
		var key definitionKey
		var namespace, storageType, registeredAt string
		var raw []byte
		if err := row.Scan(&key.id, &key.version, &namespace, &raw, &storageType, &registeredAt); err != nil {
			return err
		}
		entry := catalog[key]
		if entry == nil {
			return fmt.Errorf("unapproved stored definition %s", key)
		}
		if namespace != entry.namespace || storageType != "text" || !bytes.Equal(raw, entry.raw) {
			return fmt.Errorf("stored definition %s row identity or exact bytes differ", key)
		}
		if _, err := parseTime(registeredAt); err != nil {
			return fmt.Errorf("definition %s registered_at: %w", key, err)
		}
		stored[key] = entry
		return nil
	})
	if err != nil {
		return nil, err
	}

	verified := make(map[definitionKey]bool)
	err = readRows(ctx, tx, `
		SELECT id, version, namespace, provenance, typeof(provenance)
		FROM managed_host_versions ORDER BY id, version`, func(row *sql.Rows) error {
		var key definitionKey
		var namespace, storageType string
		var raw []byte
		if err := row.Scan(&key.id, &key.version, &namespace, &raw, &storageType); err != nil {
			return err
		}
		entry := stored[key]
		if entry == nil {
			return fmt.Errorf("compatibility provenance refers to absent definition %s", key)
		}
		if namespace != entry.namespace || storageType != "blob" || !bytes.Equal(raw, entry.provenance) {
			return fmt.Errorf("definition %s compatibility provenance differs from the trusted release", key)
		}
		verified[key] = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	for key := range stored {
		if !verified[key] {
			return nil, fmt.Errorf("definition %s is missing trusted managed compatibility provenance", key)
		}
	}
	return stored, nil
}

func registerMissing(ctx context.Context, tx *sql.Tx, missing []*approvedVersion) error {
	registeredAt := time.Now().UTC().Format(time.RFC3339Nano)
	for _, entry := range missing {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO workflow_definitions (id, version, namespace, definition, registered_at)
			VALUES (?, ?, ?, ?, ?)`, entry.key.id, entry.key.version, entry.namespace, string(entry.raw), registeredAt)
		if err != nil {
			return fmt.Errorf("insert definition %s: %w", entry.key, err)
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO managed_host_versions (id, version, namespace, provenance)
			VALUES (?, ?, ?, ?)`, entry.key.id, entry.key.version, entry.namespace, entry.provenance)
		if err != nil {
			return fmt.Errorf("insert compatibility provenance for %s: %w", entry.key, err)
		}
	}
	return nil
}

func readRows(ctx context.Context, tx *sql.Tx, query string, read func(*sql.Rows) error) error {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := read(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func parseTime(raw string) (time.Time, error) { return time.Parse(time.RFC3339Nano, raw) }
