# Database to CSV

Exports database tables to CSV files (`db.table-input → csv.output`). Every output has
the same path, `out/{name}/{{ transform.id }}.csv`: the expression gives the id of the
output step, so a copied pair of steps writes its own file without changing the path.

## What it creates

- `connections/{name}.yaml` – the database, an SQLite file `data/{name}.db`.
- `pipelines/{name}.pipeline.yaml` – reads the tables `customers` and `orders` and
  writes `out/{name}/customers.csv` and `out/{name}/orders.csv`.
- `workflows/{name}.workflow.yaml` – creates the folder `out/{name}` and runs the
  pipeline; the outputs count the rows of each file.
- `workflows/{name}-sample.workflow.yaml` – creates both tables with a few rows, to try
  the export; not needed with a database of your own.

```yaml file=connections/{name}.yaml
# The database: an SQLite file, created on first use. For PostgreSQL or SQL Server
# change type and with (host, database, user, password: ${secret:NAME}).
kind: Connection
apiVersion: runnel/v1
name: "{name}"
description: Database the tables are exported from
type: sqlite
with:
  path: data/{name}.db
```

```yaml file=pipelines/{name}.pipeline.yaml
# Exports two tables. Each output writes to out/{name}/<its id>.csv: the path is the same
# in both, {{ transform.id }} gives the id of the output step. For another table copy a
# pair of steps and give the output the name of the file as id.
kind: Pipeline
apiVersion: runnel/v1
name: "{name}"
transforms:
  - id: read-customers
    type: db.table-input
    with:
      connection: "{name}"
      sql: SELECT id, name, city FROM customers ORDER BY id
  - id: customers
    type: csv.output
    with:
      path: "out/{name}/{{ transform.id }}.csv"
      delimiter: ";"
  - id: read-orders
    type: db.table-input
    with:
      connection: "{name}"
      sql: SELECT id, customer, amount, day FROM orders ORDER BY id
  - id: orders
    type: csv.output
    with:
      path: "out/{name}/{{ transform.id }}.csv"
      delimiter: ";"
links:
  - { from: read-customers, to: customers }
  - { from: read-orders, to: orders }
```

```yaml file=workflows/{name}.workflow.yaml
# Creates the folder out/{name} and exports the tables with the pipeline.
#   runnel run workflows/{name}.workflow.yaml
kind: Workflow
apiVersion: runnel/v1
name: "{name}"
outputs:
  - name: CUSTOMERS
    type: int
    value: "{{ results.export.output.transforms.customers.written }}"
  - name: ORDERS
    type: int
    value: "{{ results.export.output.transforms.orders.written }}"
actions:
  - id: start
    type: core.start
  - id: folder
    type: file.mkdir
    with:
      path: out/{name}
  - id: export
    type: core.run-pipeline
    with:
      pipeline: pipelines/{name}.pipeline.yaml
  - id: report
    type: core.log
    with:
      message: "{{ results.export.output.transforms.customers.written }} customers and {{ results.export.output.transforms.orders.written }} orders written to out/{name}"
links:
  - { from: start, to: folder }
  - { from: folder, to: export }
  - { from: export, to: report }
```

```yaml file=workflows/{name}-sample.workflow.yaml
# Creates the tables customers and orders with a few rows to try the export; running it
# again changes nothing. Not needed with a database of your own.
#   runnel run workflows/{name}-sample.workflow.yaml
kind: Workflow
apiVersion: runnel/v1
name: "{name}-sample"
actions:
  - id: start
    type: core.start
  - id: customers
    type: db.execute
    with:
      connection: "{name}"
      sql: CREATE TABLE IF NOT EXISTS customers (id INTEGER PRIMARY KEY, name TEXT NOT NULL, city TEXT)
  - id: orders
    type: db.execute
    with:
      connection: "{name}"
      sql: CREATE TABLE IF NOT EXISTS orders (id INTEGER PRIMARY KEY, customer INTEGER NOT NULL, amount NUMERIC, day DATE)
  - id: customer-rows
    type: db.execute
    with:
      connection: "{name}"
      sql: INSERT OR IGNORE INTO customers (id, name, city) VALUES (1, 'Müller GmbH', 'Köln'), (2, 'Huber KG', 'Wien'), (3, 'Weber AG', 'Zürich')
  - id: order-rows
    type: db.execute
    with:
      connection: "{name}"
      sql: INSERT OR IGNORE INTO orders (id, customer, amount, day) VALUES (101, 1, 1250.00, '2026-11-02'), (102, 2, 980.50, '2026-11-03'), (103, 1, 49.90, '2026-11-05')
links:
  - { from: start, to: customers }
  - { from: customers, to: orders }
  - { from: orders, to: customer-rows }
  - { from: customer-rows, to: order-rows }
```

`{{ transform.id }}` in `path` is evaluated once per run, before the file is opened.

## Setup

Nothing is needed to try it. For your own data:

- **Database:** change the connection `{name}` to your database (`type: postgres` or
  `sqlserver` with host, database, user and `password: ${secret:NAME}`), then set the
  secret in the editor on the connection or with `runnel secret set NAME`.
- **Tables:** change the queries in `sql`; for another table copy a pair of steps and
  give the output the name of the file as its id.

## Try it

Run the sample once, then the export, in the editor or in the project folder:

```powershell
runnel run workflows/{name}-sample.workflow.yaml
runnel run workflows/{name}.workflow.yaml
```

`out/{name}/customers.csv` has 3 customers, `out/{name}/orders.csv` 3 orders.

## Adapt it

- Values for a query go under `params` as `@name`, never into the SQL text, e.g.
  `WHERE day >= @from` with `params: { from: "${FROM}" }`.
- A date in the file name: `path: "out/{name}/{{ transform.id }}-{{ formatDate(today(), 'yyyy-MM-dd') }}.csv"`.
- `fields` on an output chooses and orders the columns and sets their format, e.g.
  `{ name: amount, format: "#.##0,00" }`.
