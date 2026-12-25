# CSV to database, with tests

Imports a CSV file into a database table like the template “CSV to database”
(`csv.input → core.convert → db.upsert`), and adds two tests for the pipeline. A test
gives the pipeline rows from the test file instead of the CSV file and compares the rows
that reach a step with the expected ones; it writes nothing, neither to the database nor
to `out/`. So you can change the conversion and check in a second that it still does what
it should, in the editor or in a build pipeline with `runnel test`.

## What it creates

- `{name}/{name}.connection.yaml` – the database, an SQLite file `data/{name}.db` that is
  created on first use.
- `{name}/{name}.workflow.yaml` – creates the table `customers` if it is missing and
  runs the pipeline for the file in the parameter `INPUT`; the outputs `WRITTEN` and
  `REJECTED` count the rows.
- `{name}/{name}.pipeline.yaml` – reads the CSV file, converts `id`, `revenue` and
  `since`, and writes the rows with `db.upsert` by the key `id`. Rows with errors go to
  `out/{name}-rejected.csv` with the reason in `_error`.
- `{name}/{name}-converts.test.yaml` – two valid rows: both reach `write` with numbers and
  dates converted, none is rejected.
- `{name}/{name}-rejects.test.yaml` – a row with `k. A.` as revenue goes to `rejected`
  with the field and the step that failed; the valid row is still written.

```yaml file={name}/{name}.connection.yaml
# The database: an SQLite file, created on first use. For PostgreSQL or SQL Server
# change type and with (host, database, user, password: ${secret:NAME}).
kind: Connection
apiVersion: runnel/v1
description: Database the CSV rows are written to
type: sqlite
with:
  path: data/{name}.db
```

```yaml file={name}/{name}.workflow.yaml
# Creates the table if it is missing and imports the CSV file INPUT with the pipeline.
#   runnel run {name}/{name}.workflow.yaml
#   runnel run --param INPUT=data/other.csv {name}/{name}.workflow.yaml
kind: Workflow
apiVersion: runnel/v1
parameters:
  - name: INPUT
    description: CSV file to import, relative to the project
    default: data/{name}.csv
outputs:
  - name: WRITTEN
    type: int
    value: "{{ results.import.output.transforms.write.written }}"
  - name: REJECTED
    type: int
    value: "{{ results.import.output.errors }}"
actions:
  - id: start
    type: core.start
  - id: out
    type: file.mkdir
    with:
      path: out
  - id: table
    type: db.execute
    with:
      connection: "{name}"
      sql: |
        CREATE TABLE IF NOT EXISTS customers (
          id INTEGER PRIMARY KEY,
          name TEXT NOT NULL,
          email TEXT,
          revenue NUMERIC,
          since DATE
        )
  - id: import
    type: core.run-pipeline
    with:
      pipeline: "{name}"
      params:
        INPUT: ${INPUT}
  - id: report
    type: core.log
    with:
      message: "{{ results.import.output.transforms.write.written }} rows written, {{ results.import.output.errors }} rejected (see out/{name}-rejected.csv)"
links:
  - { from: start, to: out }
  - { from: out, to: table }
  - { from: table, to: import }
  - { from: import, to: report }
```

```yaml file={name}/{name}.pipeline.yaml
# Reads the CSV file INPUT (separated by ";", values as text), converts the numbers and
# dates and writes each row into the table customers: a row with the same id is
# updated, otherwise inserted. A row whose values cannot be converted goes over the
# error link to out/{name}-rejected.csv instead of stopping the pipeline.
kind: Pipeline
apiVersion: runnel/v1
parameters:
  - name: INPUT
    description: CSV file to import, relative to the project
    default: data/{name}.csv
transforms:
  - id: read
    type: csv.input
    with:
      path: ${INPUT}
      delimiter: ";"
  - id: convert
    type: core.convert
    with:
      fields:
        - { name: id, type: int }
        - { name: revenue, type: decimal, format: "#.##0,00" }
        - { name: since, type: date, format: dd.MM.yyyy }
  - id: write
    type: db.upsert
    with:
      connection: "{name}"
      table: customers
      keys: [id]
      fields: [id, name, email, revenue, since]
  - id: rejected
    type: csv.output
    with:
      path: out/{name}-rejected.csv
      delimiter: ";"
links:
  - { from: read, to: convert }
  - { from: convert, to: write }
  - { from: convert, to: rejected, type: error }
```

```yaml file={name}/{name}-converts.test.yaml
# Test of the pipeline {name} without a CSV file and without a database: "read" gives
# the rows below instead of reading INPUT, and the rows that reach "write" are compared
# with those expected, in this order; nothing is written to the database.
#   runnel test {name}/
kind: Test
apiVersion: runnel/v1
description: Converts numbers and dates in German format
pipeline: "{name}"
inputs:
  read:
    records:
      - { id: "1", name: Müller GmbH, email: info@mueller.example, revenue: "1.250,00", since: 02.01.2024 }
      - { id: "2", name: Huber KG, email: office@huber.example, revenue: "980,50", since: 15.03.2025 }
expect:
  write:
    records:
      - { id: 1, name: Müller GmbH, email: info@mueller.example, revenue: 1250, since: 2024-01-02 }
      - { id: 2, name: Huber KG, email: office@huber.example, revenue: 980.5, since: 2025-03-15 }
  rejected:
    records: []
```

```yaml file={name}/{name}-rejects.test.yaml
# Test of the pipeline {name}: a row whose revenue is not a number goes over the error
# link to "rejected", unchanged and with the field and the step that failed; the other
# row is written. The text of the reason (_error) is not compared.
#   runnel test {name}/
kind: Test
apiVersion: runnel/v1
description: Rejects a row whose revenue is not a number
pipeline: "{name}"
inputs:
  read:
    records:
      - { id: "1", name: Müller GmbH, email: info@mueller.example, revenue: "1.250,00", since: 02.01.2024 }
      - { id: "3", name: Weber AG, email: kontakt@weber.example, revenue: k. A., since: 01.07.2025 }
expect:
  write:
    records:
      - { id: 1, name: Müller GmbH, email: info@mueller.example, revenue: 1250, since: 2024-01-02 }
  rejected:
    ignore: [_error]
    records:
      - { id: "3", name: Weber AG, email: kontakt@weber.example, revenue: k. A., since: 01.07.2025, _errorField: revenue, _errorTransform: convert }
```

## Setup

Nothing is needed for the tests: they use neither the CSV file nor the database. For
your own data:

- **Database:** change the connection `{name}` to your database (`type: postgres` or
  `sqlserver` with host, database, user and `password: ${secret:NAME}`), then set the
  secret in the editor on the connection or with `runnel secret set NAME`. With your own
  table, remove the step `table` from the workflow.
- **Columns:** adapt `fields` in `convert` and `write` to the columns of your file and
  table, and the rows in the tests to match. SQLite and PostgreSQL need a unique index on
  the `keys`.
- **File:** set the parameter `INPUT`, or change its default.

## Try it

Open `{name}/{name}-converts.test.yaml` in the editor and press **Run test** (F5), or run
all tests of the folder in the project folder:

```powershell
runnel test {name}/
```

Both tests pass:

```text
PASSED {name}/{name}-converts.test.yaml (pipeline {name})
PASSED {name}/{name}-rejects.test.yaml (pipeline {name})
2 tests: 2 passed, 0 failed, 0 with errors
```

Now see a test fail: in `convert`, change the format of `revenue` to `#,##0.00` (English
format) and run the tests again. The German amounts are no longer numbers, so the rows go
to `rejected` instead of `write`. `runnel test` names each difference with step and row,
or field, and ends with exit code 1:

```text
FAILED {name}/{name}-converts.test.yaml (pipeline {name})
  rejected row 1: extra record {"_error":"record 1, field \"revenue\": \"1.250,00\" is not a number", …}
  …
  write row 1: missing record {"email":"info@mueller.example","id":1,"name":"Müller GmbH","revenue":1250,"since":"2024-01-02"}
```

Undo the change, and the tests pass again.

To import real data, save this as `data/{name}.csv` (UTF-8, separated by `;`) and run
the workflow with `runnel run {name}/{name}.workflow.yaml`:

```text
id;name;email;revenue;since
1;Müller GmbH;info@mueller.example;1.250,00;02.01.2024
2;Huber KG;office@huber.example;980,50;15.03.2025
3;Weber AG;kontakt@weber.example;k. A.;01.07.2025
```

The log shows `2 rows written, 1 rejected`, as the tests expect.

## Adapt it

- **New case, new test:** copy a test file, give it a new name ending in `.test.yaml`
  and change the rows. One file is one test.
- **Expectations from a run:** after an intended change, **Accept actual…** in the
  editor or `runnel test --update {name}/` writes the rows the pipeline now produces
  into the test files. Check the diff before you keep it.
- **Test files instead of rows:** `file: tests/{name}/customers.csv` under `inputs` or
  `expect` reads the rows from a CSV or JSON file; `path:` under `inputs` lets `read`
  read a test file with its own settings (delimiter, formats).
- **In a build pipeline:** `runnel test --json` gives the results for a CI system;
  exit code 1 means a test failed.
