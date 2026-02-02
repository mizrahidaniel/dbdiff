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
	Name         string  `json:"name"`
	Type         string  `json:"type"`
	NotNull      bool    `json:"not_null"`
	DefaultValue *string `json:"default_value"`
	PrimaryKey   bool    `json:"primary_key"`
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

	schema := &Schema{Database: dbPath, Tables: []Table{}}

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

	for _, tableName := range tableNames {
		table := Table{Name: tableName}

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

type Diff struct {
	AddedTables    []string
	RemovedTables  []string
	ModifiedTables []TableDiff
}

type TableDiff struct {
	Name           string
	AddedColumns   []string
	RemovedColumns []string
	ModifiedColumns []ColumnDiff
	AddedIndexes   []string
	RemovedIndexes []string
}

type ColumnDiff struct {
	Name      string
	OldType   string
	NewType   string
	OldNotNull bool
	NewNotNull bool
}

func loadSchema(path string) (*Schema, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	var schema Schema
	if err := json.Unmarshal(data, &schema); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %w", err)
	}

	return &schema, nil
}

func compareSchemas(oldSchema, newSchema *Schema) *Diff {
	diff := &Diff{}

	oldTables := make(map[string]*Table)
	newTables := make(map[string]*Table)

	for i := range oldSchema.Tables {
		oldTables[oldSchema.Tables[i].Name] = &oldSchema.Tables[i]
	}

	for i := range newSchema.Tables {
		newTables[newSchema.Tables[i].Name] = &newSchema.Tables[i]
	}

	for name := range newTables {
		if _, exists := oldTables[name]; !exists {
			diff.AddedTables = append(diff.AddedTables, name)
		}
	}

	for name := range oldTables {
		if _, exists := newTables[name]; !exists {
			diff.RemovedTables = append(diff.RemovedTables, name)
		}
	}

	for name, oldTable := range oldTables {
		newTable, exists := newTables[name]
		if !exists {
			continue
		}

		tableDiff := compareTable(oldTable, newTable)
		if tableDiff != nil {
			diff.ModifiedTables = append(diff.ModifiedTables, *tableDiff)
		}
	}

	return diff
}

func compareTable(oldTable, newTable *Table) *TableDiff {
	diff := &TableDiff{Name: oldTable.Name}

	oldCols := make(map[string]*Column)
	newCols := make(map[string]*Column)

	for i := range oldTable.Columns {
		oldCols[oldTable.Columns[i].Name] = &oldTable.Columns[i]
	}

	for i := range newTable.Columns {
		newCols[newTable.Columns[i].Name] = &newTable.Columns[i]
	}

	for name := range newCols {
		if _, exists := oldCols[name]; !exists {
			diff.AddedColumns = append(diff.AddedColumns, name)
		}
	}

	for name := range oldCols {
		if _, exists := newCols[name]; !exists {
			diff.RemovedColumns = append(diff.RemovedColumns, name)
		}
	}

	for name, oldCol := range oldCols {
		newCol, exists := newCols[name]
		if !exists {
			continue
		}

		if oldCol.Type != newCol.Type || oldCol.NotNull != newCol.NotNull {
			diff.ModifiedColumns = append(diff.ModifiedColumns, ColumnDiff{
				Name:       name,
				OldType:    oldCol.Type,
				NewType:    newCol.Type,
				OldNotNull: oldCol.NotNull,
				NewNotNull: newCol.NotNull,
			})
		}
	}

	oldIdxs := make(map[string]bool)
	newIdxs := make(map[string]bool)

	for _, idx := range oldTable.Indexes {
		oldIdxs[idx.Name] = true
	}

	for _, idx := range newTable.Indexes {
		newIdxs[idx.Name] = true
	}

	for name := range newIdxs {
		if !oldIdxs[name] {
			diff.AddedIndexes = append(diff.AddedIndexes, name)
		}
	}

	for name := range oldIdxs {
		if !newIdxs[name] {
			diff.RemovedIndexes = append(diff.RemovedIndexes, name)
		}
	}

	if len(diff.AddedColumns) == 0 && len(diff.RemovedColumns) == 0 &&
		len(diff.ModifiedColumns) == 0 && len(diff.AddedIndexes) == 0 &&
		len(diff.RemovedIndexes) == 0 {
		return nil
	}

	return diff
}

func printDiff(diff *Diff) {
	hasChanges := false

	if len(diff.AddedTables) > 0 {
		hasChanges = true
		fmt.Println("+ Added tables:")
		for _, name := range diff.AddedTables {
			fmt.Printf("  + %s\n", name)
		}
	}

	if len(diff.RemovedTables) > 0 {
		hasChanges = true
		fmt.Println("- Removed tables:")
		for _, name := range diff.RemovedTables {
			fmt.Printf("  - %s\n", name)
		}
	}

	if len(diff.ModifiedTables) > 0 {
		hasChanges = true
		fmt.Println("~ Modified tables:")
		for _, table := range diff.ModifiedTables {
			fmt.Printf("  %s:\n", table.Name)

			for _, col := range table.AddedColumns {
				fmt.Printf("    + column: %s\n", col)
			}

			for _, col := range table.RemovedColumns {
				fmt.Printf("    - column: %s\n", col)
			}

			for _, col := range table.ModifiedColumns {
				if col.OldType != col.NewType {
					fmt.Printf("    ~ column: %s (%s → %s)\n", col.Name, col.OldType, col.NewType)
				}
				if col.OldNotNull != col.NewNotNull {
					nullStr := "NULL → NOT NULL"
					if !col.NewNotNull {
						nullStr = "NOT NULL → NULL"
					}
					fmt.Printf("    ~ column: %s (%s)\n", col.Name, nullStr)
				}
			}

			for _, idx := range table.AddedIndexes {
				fmt.Printf("    + index: %s\n", idx)
			}

			for _, idx := range table.RemovedIndexes {
				fmt.Printf("    - index: %s\n", idx)
			}
		}
	}

	if !hasChanges {
		fmt.Println("No schema changes detected.")
	}
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage:\n")
		fmt.Fprintf(os.Stderr, "  dbdiff snapshot <database.db>   Snapshot schema to JSON\n")
		fmt.Fprintf(os.Stderr, "  dbdiff compare <old.json> <new.json>  Compare two schemas\n")
		os.Exit(1)
	}

	command := os.Args[1]

	switch command {
	case "snapshot":
		if len(os.Args) < 3 {
			fmt.Fprintf(os.Stderr, "Usage: dbdiff snapshot <database.db>\n")
			os.Exit(1)
		}

		dbPath := os.Args[2]
		schema, err := snapshotSQLite(dbPath)
		if err != nil {
			log.Fatalf("Error: %v\n", err)
		}

		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(schema); err != nil {
			log.Fatalf("Failed to encode JSON: %v\n", err)
		}

	case "compare":
		if len(os.Args) < 4 {
			fmt.Fprintf(os.Stderr, "Usage: dbdiff compare <old.json> <new.json>\n")
			os.Exit(1)
		}

		oldPath := os.Args[2]
		newPath := os.Args[3]

		oldSchema, err := loadSchema(oldPath)
		if err != nil {
			log.Fatalf("Error loading old schema: %v\n", err)
		}

		newSchema, err := loadSchema(newPath)
		if err != nil {
			log.Fatalf("Error loading new schema: %v\n", err)
		}

		diff := compareSchemas(oldSchema, newSchema)
		printDiff(diff)

	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", command)
		fmt.Fprintf(os.Stderr, "Valid commands: snapshot, compare\n")
		os.Exit(1)
	}
}
