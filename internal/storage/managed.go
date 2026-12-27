package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sync"
	"time"
)

// managedSchemaVersion pins the SQLite schema understood by the private managed
// host. Updating it requires qualifying the new dispatch-reachable state.
const managedSchemaVersion = 8

const managedVersionsDDL = `CREATE TABLE managed_host_versions (
	id TEXT NOT NULL,
	version TEXT NOT NULL,
	namespace TEXT NOT NULL,
	provenance BLOB NOT NULL,
	PRIMARY KEY (id, version)
)`

// WorkflowStarted's frozen payload does not carry definition identity. Bind it
// when SQLite first inserts the instance projection so reopen can detect a
// projection reparented to another approved version.
const managedInstancesDDL = `CREATE TABLE managed_host_instances (
	instance_id TEXT NOT NULL PRIMARY KEY,
	id TEXT NOT NULL,
	version TEXT NOT NULL,
	namespace TEXT NOT NULL
)`

const managedInstanceBindingDDL = `CREATE TRIGGER managed_host_bind_instance
AFTER INSERT ON workflow_instances
BEGIN
	INSERT INTO managed_host_instances (instance_id, id, version, namespace)
	SELECT NEW.instance_id, id, version, namespace FROM managed_host_versions
	WHERE id = NEW.definition_id AND version = NEW.definition_version AND namespace = NEW.namespace;
	SELECT CASE WHEN changes() != 1 THEN RAISE(ABORT, 'managed instance requires registered compatibility provenance') END;
END`

func createManagedObjects(ctx context.Context, tx *sql.Tx) error {
	for _, statement := range []string{managedVersionsDDL, managedInstancesDDL, managedInstanceBindingDDL} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

// OpenManagedSQLite opens a private database under an already-held lifecycle
// lease. It verifies the exact storage schema before running qualify. For a new
// database, bootstrap, qualification and guarded registration share a single
// SQLite transaction. Existing databases must already have the pinned schema.
func OpenManagedSQLite(ctx context.Context, path string, qualify func(context.Context, *sql.Tx) error) (_ *DB, err error) {
	// The owner has already created the private file, if needed. SQLite must
	// never create a new database by interpreting the supplied path as a DSN.
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "mode=rw&_txlock=immediate&_pragma=busy_timeout%285000%29&_pragma=foreign_keys%28ON%29&_pragma=synchronous%28NORMAL%29"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, fmt.Errorf("open managed SQLite: %w", err)
	}
	db.SetMaxOpenConns(1)
	defer func() {
		if err != nil {
			err = errors.Join(err, db.Close())
		}
	}()

	if err = prepareManagedSQLite(ctx, db, qualify); err != nil {
		return nil, err
	}
	// Journal mode is connection maintenance and must run outside a transaction.
	// A failure at this point may retain the fully qualified inert version set.
	var mode string
	if err = db.QueryRowContext(ctx, `PRAGMA journal_mode=WAL`).Scan(&mode); err != nil {
		return nil, fmt.Errorf("set managed SQLite journal mode: %w", err)
	}
	if mode != "wal" {
		return nil, fmt.Errorf("managed SQLite journal mode is %q, expected wal", mode)
	}
	return &DB{db: db, stmts: newStmtCache(db)}, nil
}

func prepareManagedSQLite(ctx context.Context, db *sql.DB, qualify func(context.Context, *sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin managed SQLite startup transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := qualifyManagedSchema(ctx, tx); err != nil {
		return fmt.Errorf("managed SQLite schema: %w", err)
	}
	if err := qualify(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit managed SQLite startup transaction: %w", err)
	}
	return nil
}

func qualifyManagedSchema(ctx context.Context, tx *sql.Tx) error {
	for _, setting := range []string{"application_id", "user_version"} {
		var value int
		if err := tx.QueryRowContext(ctx, "PRAGMA "+setting).Scan(&value); err != nil {
			return err
		}
		if value != 0 {
			return fmt.Errorf("unexpected SQLite %s %d", setting, value)
		}
	}

	baseline, err := managedSchema()
	if err != nil {
		return err
	}
	rows, err := readManagedSchema(ctx, tx)
	if err != nil {
		return err
	}
	switch {
	case len(rows) == 0:
		if err := createManagedBaseline(ctx, tx); err != nil {
			return err
		}
		fallthrough
	case slices.Equal(rows, baseline.engine):
		if err := createManagedObjects(ctx, tx); err != nil {
			return err
		}
	case slices.Equal(rows, baseline.managed):
	default:
		return errors.New("unsupported SQLite schema objects")
	}

	var check string
	if err := tx.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&check); err != nil {
		return err
	}
	if check != "ok" {
		return fmt.Errorf("SQLite quick check failed: %s", check)
	}
	versions, err := tx.QueryContext(ctx, "SELECT version, applied_at FROM schema_version ORDER BY version")
	if err != nil {
		return err
	}
	defer func() { _ = versions.Close() }()
	expected := 1
	for versions.Next() {
		var version int
		var appliedAt string
		if err := versions.Scan(&version, &appliedAt); err != nil {
			return err
		}
		if version != expected || version > managedSchemaVersion {
			return fmt.Errorf("unsupported SQLite schema version %d, expected %d", version, expected)
		}
		if _, err := time.Parse(time.RFC3339Nano, appliedAt); err != nil {
			return fmt.Errorf("malformed SQLite migration timestamp: %w", err)
		}
		expected++
	}
	if err := versions.Err(); err != nil {
		return err
	}
	if expected != managedSchemaVersion+1 {
		return fmt.Errorf("unsupported SQLite schema version %d, expected %d", expected-1, managedSchemaVersion)
	}
	return nil
}

type schemaObject struct {
	kind, name, table string
	definition        sql.NullString
}

type schemaInventories struct {
	engine, managed []schemaObject
}

var managedSchema = sync.OnceValues(func() (schemaInventories, error) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return schemaInventories{}, err
	}
	defer func() { _ = db.Close() }()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return schemaInventories{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := createManagedBaseline(ctx, tx); err != nil {
		return schemaInventories{}, err
	}
	engine, err := readManagedSchema(ctx, tx)
	if err != nil {
		return schemaInventories{}, err
	}
	if err := createManagedObjects(ctx, tx); err != nil {
		return schemaInventories{}, err
	}
	managed, err := readManagedSchema(ctx, tx)
	return schemaInventories{engine: engine, managed: managed}, err
})

func readManagedSchema(ctx context.Context, tx *sql.Tx) ([]schemaObject, error) {
	rows, err := tx.QueryContext(ctx, "SELECT type, name, tbl_name, sql FROM sqlite_schema ORDER BY type, name")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var objects []schemaObject
	for rows.Next() {
		var object schemaObject
		if err := rows.Scan(&object.kind, &object.name, &object.table, &object.definition); err != nil {
			return nil, err
		}
		objects = append(objects, object)
	}
	return objects, rows.Err()
}

func createManagedBaseline(ctx context.Context, tx *sql.Tx) error {
	migrations, err := loadMigrations()
	if err != nil {
		return err
	}
	if len(migrations) != managedSchemaVersion {
		return fmt.Errorf("managed SQLite requires exactly %d pinned migrations", managedSchemaVersion)
	}
	if _, err := tx.ExecContext(ctx, schemaVersionDDL); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for index, migration := range migrations {
		if migration.version != index+1 {
			return fmt.Errorf("unexpected SQLite migration %d", migration.version)
		}
		if _, err := tx.ExecContext(ctx, migration.sql); err != nil {
			return fmt.Errorf("apply managed SQLite migration %d: %w", migration.version, err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO schema_version (version, applied_at) VALUES (?, ?)", migration.version, now); err != nil {
			return fmt.Errorf("record managed SQLite migration %d: %w", migration.version, err)
		}
	}
	return nil
}
