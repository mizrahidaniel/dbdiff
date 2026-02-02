# dbdiff

Smart database schema differ and migration generator.

## v0.1 - SQLite Snapshot MVP

Minimal working implementation. Snapshots SQLite schemas to JSON.

### Usage

```bash
go build -o dbdiff
./dbdiff database.db > schema.json
```

### Features

- ✅ SQLite introspection
- ✅ JSON schema export
- ✅ Tables, columns, indexes

### Roadmap

1. ✅ Snapshot (this PR)
2. ⬜ Compare
3. ⬜ Generate migrations
4. ⬜ Postgres/MySQL

Shipping incrementally.
