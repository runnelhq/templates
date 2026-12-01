# API to Excel

Reads all pages of a JSON API with `http.request` and writes the items to a sheet of an
Excel workbook (`excel.output`). The example reads the releases of a GitHub repository
through the public GitHub REST API, without sign-in; the same steps fit any API that
returns a list of objects.

## What it creates

- `connections/{name}.yaml` – an `http` connection to the API (`baseUrl`).
- `workflows/{name}.workflow.yaml` – reads all pages (`paginate`, here the next page is
  in the header `Link`) and gives the items to the pipeline as records.
- `pipelines/{name}.pipeline.yaml` – takes the records (`core.from-result`), keeps and
  renames the fields, reads the time as a date and writes `out/{name}.xlsx`.

```yaml file=connections/{name}.yaml
# The API: here the public GitHub REST API, without sign-in (60 requests per hour).
# For an API with a key add auth: bearer and token: ${secret:NAME}.
kind: Connection
apiVersion: runnel/v1
name: "{name}"
description: JSON API the items are read from
type: http
with:
  baseUrl: https://api.github.com/
  headers:
    Accept: application/vnd.github+json
```

```yaml file=workflows/{name}.workflow.yaml
# Reads all releases of a GitHub repository, page by page (the next page is in the
# header Link), and gives them to the pipeline, which writes out/{name}.xlsx.
#   runnel run workflows/{name}.workflow.yaml
#   runnel run --param REPO=owner/name workflows/{name}.workflow.yaml
kind: Workflow
apiVersion: runnel/v1
name: "{name}"
parameters:
  - name: REPO
    description: Repository as owner/name
    default: cli/cli
outputs:
  - name: ROWS
    type: int
    value: "{{ results.fetch.output.count }}"
actions:
  - id: start
    type: core.start
  - id: fetch
    type: http.request
    with:
      connection: "{name}"
      url: repos/${REPO}/releases
      paginate:
        style: link
        size: 100
        sizeParam: per_page
        maxPages: 20
      timeout: 30s
  - id: out
    type: file.mkdir
    with:
      path: out
  - id: workbook
    type: core.run-pipeline
    with:
      pipeline: pipelines/{name}.pipeline.yaml
      records: "{{ results.fetch.output.items }}"
  - id: report
    type: core.log
    with:
      message: "{{ results.fetch.output.count }} items from {{ results.fetch.output.pages }} page(s) written to out/{name}.xlsx"
links:
  - { from: start, to: fetch }
  - { from: fetch, to: out }
  - { from: out, to: workbook }
  - { from: workbook, to: report }
```

```yaml file=pipelines/{name}.pipeline.yaml
# Receives the items of the API from the workflow (records), keeps and renames the
# fields for the sheet, reads the time as a date and writes the workbook out/{name}.xlsx.
# The header is bold and frozen; the sheet is replaced on every run.
kind: Pipeline
apiVersion: runnel/v1
name: "{name}"
transforms:
  - id: items
    type: core.from-result
  - id: fields
    type: core.select-fields
    with:
      fields:
        - { name: tag_name, as: Tag }
        - { name: name, as: Name }
        - { name: published_at, as: Published }
        - { name: prerelease, as: Prerelease }
        - { name: html_url, as: Link }
  - id: types
    type: core.convert
    with:
      fields:
        - { name: Published, type: datetime }
        - { name: Prerelease, type: bool }
  - id: write
    type: excel.output
    with:
      path: out/{name}.xlsx
      sheet: Items
      fields:
        - { name: Tag }
        - { name: Name }
        - { name: Published, format: dd.MM.yyyy HH:mm }
        - { name: Prerelease }
        - { name: Link }
links:
  - { from: items, to: fields }
  - { from: fields, to: types }
  - { from: types, to: write }
```

## Setup

Nothing is needed to try it with GitHub. For your own API:

- **Address and sign-in:** change `baseUrl` in the connection; for a key add
  `auth: bearer` and `token: ${secret:NAME}` and set the secret in the editor on the
  connection or with `runnel secret set NAME`.
- **Pages:** set `paginate` in the workflow to the way the API pages – `link`, `url`
  (address of the next page in the body), `cursor`, `page` or `offset` – and `items` to
  the list in the body, e.g. `data`.
- **Columns:** adapt `fields` in the pipeline to the fields of the items.

## Try it

Run the workflow in the editor, or in the project folder:

```powershell
runnel run workflows/{name}.workflow.yaml
runnel run --param REPO=owner/name workflows/{name}.workflow.yaml
```

Open `out/{name}.xlsx`: one row per release, the header bold and frozen, `Published` as
an Excel date.

## Adapt it

- `maxPages` (here 20) and `maxItems` (default 10,000) limit what is read; more fails the
  action. For larger amounts read the pages in a loop or a pipeline.
- `ifExists: sheet` on `write` replaces only this sheet and keeps the other sheets,
  charts and formulas of an existing workbook.
- `excelFormat` on a field sets an Excel number format, e.g. `"#,##0.00 \"€\""`.
