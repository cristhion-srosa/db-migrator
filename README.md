# DB Migrator

A desktop application for migrating data between MySQL and PostgreSQL databases. Built with Go and Vue 3 using the Wails framework, it provides a guided wizard interface for schema mapping, data validation, type transformation, and migration execution with real-time progress tracking.

## Features

- **Cross-database migration** -- Migrate data between MySQL and PostgreSQL in any direction
- **Schema introspection** -- Automatically reads tables, columns, types, primary keys, foreign keys, and unique constraints
- **Intelligent auto-mapping** -- Matches tables and columns by name similarity
- **Type normalization** -- Detects type mismatches across databases (e.g. MySQL `tinyint(1)` vs PostgreSQL `boolean`)
- **Data validation** -- Pre-migration checks identify invalid dates, type mismatches, and null constraint violations
- **Transform rules** -- Configurable rules with exact, prefix, suffix, contains, and default matching. Includes automatic type coercion with Brazilian Portuguese support (`sim/nao`, `S/N`, comma decimals)
- **FK-aware migration** -- Topological sorting by foreign key dependencies with automatic ID remapping
- **Batch processing** -- Efficient batch inserts (500 rows) and fetches (10,000 rows) wrapped in transactions
- **Real-time progress** -- Live progress bar, structured logs, and cancel support via event streaming
- **Graceful shutdown** -- Context cancellation for stopping migrations mid-execution

## How It Works

A 5-step wizard guides you through the migration process:

1. **Connect** -- Enter connection details for origin and target databases
2. **Map Tables** -- Auto-detect or manually configure table mappings
3. **Map Columns** -- Match columns between tables, review type mismatches
4. **Transform** -- (Only shown if mismatches exist) Validate data and create transform rules
5. **Migrate** -- Review the plan, execute, and monitor progress with live logs

## Prerequisites

- Go 1.23+
- Node.js 16+
- Wails CLI: `go install github.com/wailsapp/wails/v2/cmd/wails@latest`

## Getting Started

```bash
# Development with hot reload
wails dev

# Production build (output in build/bin/)
wails build

# Frontend only
cd frontend && npm install && npm run dev
```

## Testing

```bash
go test ./...                                  # All tests
go test ./domain/rule                          # Single package
go test -v ./infrastructure/migration          # Verbose
go test -run TestAutoMapTables ./application   # Single test
go test -cover ./...                           # With coverage
```

## Tech Stack

| Layer | Technology |
|-------|------------|
| Backend | Go 1.23 |
| Desktop framework | Wails v2 |
| Frontend | Vue 3, TypeScript, Vite |
| Database drivers | go-sql-driver/mysql, lib/pq |
| Testing | testify (assert/require) |

## Project Structure

```
db-migrator/
├── domain/           # Entities, ports (interfaces), business rules
│   ├── entity/       # ConnectionConfig, SchemaInfo, TableMapping, MigrationPlan
│   ├── port/         # DatabasePort, EventEmitterPort, IDTrackerPort
│   └── rule/         # Type normalization, transform rules, auto-conversion
├── application/      # Use cases: connection, mapping, migration services
├── infrastructure/   # Adapters: MySQL, PostgreSQL, Wails event emitter, ID tracker
├── frontend/src/     # Vue 3 SPA: pages, components, composables
├── app.go            # Composition root, Wails service bindings
└── main.go           # Application entry point
```

## Roadmap

- [x] Batch inserts with transaction wrapping
- [x] Pre-migration data validation
- [X] Add unity tests
- [ ] Performance optimizations
- [ ] Support multiple origins at the same time
- [X] Export/import migration config
- [ ] Autosave progress during each step
- [ ] Release `.app` and `.exe` versioning
- [ ] Add a changelog
- [ ] Add more configuration options
- [X] Add options to config insert and fetch batch sizes
- [ ] Support more types of invalid data
- [ ] More options to transform invalid data
- [X/N] Merge/create options for tables (create is now supported, merge will be added still)
- [X] Option to keep or recreate origin IDs
- [X] Support to migrate numeric do uuid primary keys
- [ ] Option to truncate target DB before migration
- [X] Light mode
- [X] More language options
- [ ] Code quality improvements (my primary focus is to make the app work, code quality comes second)

## License

[MIT](LICENSE)
