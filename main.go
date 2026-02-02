package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"

	_ "github.com/mattn/go-sqlite3"
)

type Column struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	NotNull   bool   `json:"not_null"`
	DefaultValue *string `json:"default_value"`
	PrimaryKey bool   `json:"primary_key"`
}

type Index struct {
	Name    string   `json:"name"`
	Unique  bool     `json:"unique"`
	Columns []string `json:"columns"`
}

type Table struct {
	Name    string   `json:"name"`
	Columns []Column `json:"columns"`
	Indexes []Index  `json:"indexes"`
}

type Schema struct {
	Database string  `json:"database"`
	Tables   []Table `json:"tables"`
}

func snapshotSQLite(dbPath string) (*Schema, error) {
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	schema := &Schema{
		Database: dbPath,
		Tables:   []Table{},
	}

	// Get all tables
	rows, err := db.Query("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name")
	if err != nil {
		return nil, fmt.Errorf("failed to query tables: %w", err)
	}
	defer rows.Close()

	var tableNames []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		tableNames = append(tableNames, name)
	}

	// For each table, get columns and indexes
	for _, tableName := range tableNames {
		table := Table{Name: tableName}

		// Get columns
		colRows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", tableName))
		if err != nil {
			return nil, fmt.Errorf("failed to get columns for %s: %w", tableName, err)
		}

		for colRows.Next() {
			var cid int
			var name, colType string
			var notNull, pk int
			var dfltValue *string

			if err := colRows.Scan(&cid, &name, &colType, &notNull, &dfltValue, &pk); err != nil {
				colRows.Close()
				return nil, err
			}

			table.Columns = append(table.Columns, Column{
				Name:         name,
				Type:         colType,
				NotNull:      notNull == 1,
				DefaultValue: dfltValue,
				PrimaryKey:   pk == 1,
			})
		}
		colRows.Close()

		// Get indexes
		idxRows, err := db.Query(fmt.Sprintf("PRAGMA index_list(%s)", tableName))
		if err != nil {
			return nil, fmt.Errorf("failed to get indexes for %s: %w", tableName, err)
		}

		for idxRows.Next() {
			var seq int
			var name, origin string
			var unique, partial int

			if err := idxRows.Scan(&seq, &name, &unique, &origin, &partial); err != nil {
				idxRows.Close()
				return nil, err
			}

			// Get columns for this index
			var columns []string
			colIdxRows, err := db.Query(fmt.Sprintf("PRAGMA index_info(%s)", name))
			if err != nil {
				idxRows.Close()
				return nil, err
			}

			for colIdxRows.Next() {
				var seqno, cid int
				var colName string
				if err := colIdxRows.Scan(&seqno, &cid, &colName); err != nil {
					colIdxRows.Close()
					idxRows.Close()
					return nil, err
				}
				columns = append(columns, colName)
			}
			colIdxRows.Close()

			table.Indexes = append(table.Indexes, Index{
				Name:    name,
				Unique:  unique == 1,
				Columns: columns,
			})
		}
		idxRows.Close()

		schema.Tables = append(schema.Tables, table)
	}

	return schema, nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: dbdiff <database.db>\n")
		fmt.Fprintf(os.Stderr, "\nSnapshot a SQLite database schema to JSON\n")
		os.Exit(1)
	}

	dbPath := os.Args[1]

	schema, err := snapshotSQLite(dbPath)
	if err != nil {
		log.Fatalf("Error: %v\n", err)
	}

	// Output JSON
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(schema); err != nil {
		log.Fatalf("Failed to encode JSON: %v\n", err)
	}
}
