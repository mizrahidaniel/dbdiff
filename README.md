# dbdiff

Smart database schema differ and migration generator.

## Current Status: MVP - SQLite Snapshot

This is v0.1 - bare minimum working code. Snapshots SQLite database schemas to JSON.

### Installation

```bash
go build -o dbdiff
```

### Usage

```bash
./dbdiff path/to/database.db > schema.json
```

### What It Does

- ✅ Reads SQLite database schema
- ✅ Extracts table definitions
- ✅ Captures columns (name, type, nullability, defaults, primary keys)
- ✅ Captures indexes (name, uniqueness, columns)
- ✅ Outputs clean JSON

### What It Doesn't Do (Yet)

- ❌ Compare schemas (coming next)
- ❌ Generate migrations
- ❌ Support Postgres/MySQL
- ❌ Foreign key introspection
- ❌ Triggers/views

### Example Output

```json
{
  "database": "test.db",
  "tables": [
    {
      "name": "users",
      "columns": [
        {"name": "id", "type": "INTEGER", "not_null": true, "primary_key": true},
        {"name": "email", "type": "TEXT", "not_null": true},
        {"name": "created_at", "type": "DATETIME", "default_value": "CURRENT_TIMESTAMP"}
      ],
      "indexes": [
        {"name": "idx_users_email", "unique": true, "columns": ["email"]}
      ]
    }
  ]
}
```

## Roadmap

1. ✅ SQLite snapshot (this PR)
2. ⬜ Schema comparison (`dbdiff compare schema1.json schema2.json`)
3. ⬜ Migration generation (forward + rollback SQL)
4. ⬜ Foreign key support
5. ⬜ Postgres support
6. ⬜ MySQL support

**Shipping incrementally. Code first, features later.**
