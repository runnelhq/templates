# CSV to database

Reads a CSV file, converts numbers and dates from their German format and writes each
row into a database table: a row with the same key is updated, a new one inserted
(`csv.input → core.convert → db.upsert`). Rows whose values cannot be converted go to a
file of rejected rows instead of stopping the import.

## What it creates

- `connections/{name}.yaml` – the database, an SQLite file `data/{name}.db` that is
  created on first use.
- `workflows/{name}.workflow.yaml` – creates the table `customers` if it is missing and
  runs the pipeline for the file in the parameter `INPUT`; the outputs `WRITTEN` and
  `REJECTED` count the rows.
- `pipelines/{name}.pipeline.yaml` – reads the CSV file, converts `id`, `revenue` and
  `since`, and writes the rows with `db.upsert` by the key `id`. Rows with errors go to
  `out/{name}-rejected.csv` with the reason in `_error`.

```yaml file=connections/{name}.yaml
# The database: an SQLite file, created on first use. For PostgreSQL or SQL Server
# change type and with (host, database, user, password: ${secret:NAME}).
kind: Connection
apiVersion: runnel/v1
name: "{name}"
description: Database the CSV rows are written to
type: sqlite
with:
  path: data/{name}.db
```

```yaml file=workflows/{name}.workflow.yaml
# Creates the table if it is missing and imports the CSV file INPUT with the pipeline.
#   runnel run workflows/{name}.workflow.yaml
#   runnel run --param INPUT=data/other.csv workflows/{name}.workflow.yaml
kind: Workflow
apiVersion: runnel/v1
name: "{name}"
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
      pipeline: pipelines/{name}.pipeline.yaml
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

```yaml file=pipelines/{name}.pipeline.yaml
# Reads the CSV file INPUT (separated by ";", values as text), converts the numbers and
# dates and writes each row into the table customers: a row with the same id is
# updated, otherwise inserted. A row whose values cannot be converted goes over the
# error link to out/{name}-rejected.csv instead of stopping the pipeline.
kind: Pipeline
apiVersion: runnel/v1
name: "{name}"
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

## Setup

Nothing is needed to try it: the SQLite file is created on first use. For your own data:

- **Database:** change the connection `{name}` to your database (`type: postgres` or
  `sqlserver` with host, database, user and `password: ${secret:NAME}`), then set the
  secret in the editor on the connection or with `runnel secret set NAME`. With your own
  table, remove the step `table` from the workflow.
- **Columns:** adapt `fields` in `convert` and `write` to the columns of your file and
  table. SQLite and PostgreSQL need a unique index on the `keys`.
- **File:** set the parameter `INPUT`, or change its default.

## Try it

Save this as `data/{name}.csv` in the project (UTF-8, separated by `;`):

```text
id;name;email;revenue;since
1;Müller GmbH;info@mueller.example;1.250,00;02.01.2024
2;Huber KG;office@huber.example;980,50;15.03.2025
3;Weber AG;kontakt@weber.example;k. A.;01.07.2025
```

Then run the workflow in the editor, or in the project folder:

```powershell
runnel run workflows/{name}.workflow.yaml
```

The log shows `2 rows written, 1 rejected`; the row of Weber AG is in
`out/{name}-rejected.csv` because `k. A.` is not a number. Running it again updates the
two rows instead of adding them twice.

## Adapt it

- To import every file of a folder as it arrives, combine it with the template
  “Watch a folder”.
- `commitSize` on `write` sets the rows per transaction; `update` limits the columns
  changed in existing rows.
