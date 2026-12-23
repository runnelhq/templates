# SharePoint list to Excel (Microsoft Graph)

Reads all items of a SharePoint list with Microsoft Graph and writes their columns to an
Excel workbook (`http.request` with an `m365` connection → `excel.output`). The request
goes with the token of an application registered in Microsoft Entra; no user signs in.
A test checks the pipeline without Graph and without a workbook.

## What it creates

- `{name}/{name}.connection.yaml` – an `m365` connection to the SharePoint site with the
  list. `http.request` takes addresses relative to Microsoft Graph, and
  `{{ connection.site }}` is the site as Graph names it.
- `{name}/{name}.workflow.yaml` – reads the items of the list in the parameter `LIST`
  page by page (`@odata.nextLink`) with the columns in `$expand`, and gives the columns
  of each item to the pipeline. The output `ROWS` counts the items.
- `{name}/{name}.pipeline.yaml` – keeps and renames the columns, reads `Modified` as a
  time and writes `out/{name}.xlsx` with a bold header.
- `{name}/{name}.test.yaml` – gives the pipeline two items as Graph returns them and
  compares the rows that reach `write`.

```yaml file={name}/{name}.connection.yaml
# Microsoft Graph for the SharePoint site with the list. Needs an application registered
# in Microsoft Entra with the application permission Sites.Selected (read access granted
# to this site, recommended) or Sites.Read.All, and its client secret M365_CLIENT_SECRET.
kind: Connection
apiVersion: runnel/v1
description: SharePoint site over Microsoft Graph
type: m365
with:
  tenant: ${M365_TENANT}
  clientId: ${M365_CLIENT_ID}
  clientSecret: ${secret:M365_CLIENT_SECRET}
  site: ${M365_SITE}
```

```yaml file={name}/{name}.workflow.yaml
# Reads all items of the SharePoint list LIST with Microsoft Graph, page by page (the
# next page is in @odata.nextLink), and gives their columns to the pipeline, which
# writes out/{name}.xlsx.
#   runnel run {name}/{name}.workflow.yaml
#   runnel run --param LIST=Customers {name}/{name}.workflow.yaml
kind: Workflow
apiVersion: runnel/v1
parameters:
  - name: LIST
    description: Name of the list as shown in SharePoint, or its ID
    default: Contacts
outputs:
  - name: ROWS
    type: int
    value: "{{ results.items.output.count }}"
actions:
  - id: start
    type: core.start
  - id: items
    type: http.request
    with:
      connection: "{name}"
      url: "{{ connection.site }}/lists/${LIST}/items"
      query:
        $expand: fields($select=Title,FirstName,Company,Email,Modified)
        $top: "500"
      paginate:
        style: url
        items: value
        next: "@odata.nextLink"
        maxPages: 50
  - id: out
    type: file.mkdir
    with:
      path: out
  - id: workbook
    type: core.run-pipeline
    with:
      pipeline: "{name}"
      records: "{{ map(results.items.output.items, #.fields) }}"
  - id: report
    type: core.log
    with:
      message: "{{ results.items.output.count }} items of the list ${LIST} written to out/{name}.xlsx"
links:
  - { from: start, to: items }
  - { from: items, to: out }
  - { from: out, to: workbook }
  - { from: workbook, to: report }
```

```yaml file={name}/{name}.pipeline.yaml
# Receives the columns of the list items from the workflow (records), keeps and renames
# them for the sheet, reads the time of the last change and writes out/{name}.xlsx.
# Columns are named as in Microsoft Graph (internal names, e.g. Title for the last name
# in a contact list). The sheet is replaced on every run.
kind: Pipeline
apiVersion: runnel/v1
transforms:
  - id: items
    type: core.from-result
  - id: columns
    type: core.select-fields
    with:
      fields:
        - { name: Title, as: LastName }
        - { name: FirstName }
        - { name: Company }
        - { name: Email }
        - { name: Modified }
  - id: types
    type: core.convert
    with:
      fields:
        - { name: Modified, type: datetime }
  - id: write
    type: excel.output
    with:
      path: out/{name}.xlsx
      sheet: Items
      fields:
        - { name: LastName, as: Last name }
        - { name: FirstName, as: First name }
        - { name: Company }
        - { name: Email }
        - { name: Modified, format: dd.MM.yyyy HH:mm }
links:
  - { from: items, to: columns }
  - { from: columns, to: types }
  - { from: types, to: write }
```

```yaml file={name}/{name}.test.yaml
# Test of the pipeline {name} without Microsoft Graph and without a workbook: "items"
# gives the columns of two list items as Graph returns them, and the rows that reach
# "write" are compared with those expected; out/{name}.xlsx is not written.
#   runnel test {name}/
kind: Test
apiVersion: runnel/v1
description: Keeps and renames the columns and reads the time of the last change
pipeline: "{name}"
inputs:
  items:
    records:
      - { "@odata.etag": '"1"', Title: Müller, FirstName: Anna, Company: Müller GmbH, Email: anna@mueller.example, Modified: "2026-11-02T08:15:00Z" }
      - { "@odata.etag": '"4"', Title: Huber, FirstName: Jonas, Company: Huber KG, Email: jonas@huber.example, Modified: "2026-12-01T16:40:00Z" }
expect:
  write:
    records:
      - { LastName: Müller, FirstName: Anna, Company: Müller GmbH, Email: anna@mueller.example, Modified: "2026-11-02T08:15:00Z" }
      - { LastName: Huber, FirstName: Jonas, Company: Huber KG, Email: jonas@huber.example, Modified: "2026-12-01T16:40:00Z" }
```

## Setup

| Name | Kind | Meaning |
|---|---|---|
| `M365_TENANT` | Variable | Tenant, e.g. `contoso.onmicrosoft.com`, or its ID |
| `M365_CLIENT_ID` | Variable | Application (client) ID of the registered application |
| `M365_SITE` | Variable | Site as host and path, e.g. `contoso.sharepoint.com/sites/finance` (the address from the browser works, too) |
| `M365_CLIENT_SECRET` | Secret | Client secret of the application |

1. Register an application in Microsoft Entra and give it the application permission
   `Sites.Selected` with read access granted to this site (recommended) or
   `Sites.Read.All`; create a client secret.
2. Replace the example values of `M365_TENANT`, `M365_CLIENT_ID` and `M365_SITE` in
   `project.yaml`.
3. Set the secret in the editor on the connection `{name}`, or with
   `runnel secret set M365_CLIENT_SECRET`. **Test connection** on the connection checks
   the token and the access to the site.
4. Set the columns of your list: in the workflow in `$expand`, in the pipeline in
   `columns`, `types` and `write`. Graph uses the internal names of the columns, which
   can differ from what SharePoint shows, e.g. `Title` for the last name in a contact
   list. The settings of a column in SharePoint show its internal name at the end of
   the address (`Field=…`).

## Try it

The test needs no access to Microsoft 365. Open `{name}/{name}.test.yaml` in the editor
and press **Run test** (F5), or in the project folder:

```powershell
runnel test {name}/
```

```text
PASSED {name}/{name}.test.yaml (pipeline {name})
1 test: 1 passed, 0 failed, 0 with errors
```

With the setup done, run the workflow in the editor with the name of your list in
`LIST`, or in the project folder:

```powershell
runnel run --param LIST=Contacts {name}/{name}.workflow.yaml
```

The log shows `<n> items of the list Contacts written to out/{name}.xlsx`. A list or a
site that does not exist, or a missing permission, fails the step `items` with the
answer of Graph.

## Adapt it

- **More columns:** add them to `$expand` and to the pipeline; with
  `runnel run -v` the log shows the columns Graph returns. Columns of type person or
  lookup come as `<name>LookupId`.
- **Filter:** `$filter` in `query`, e.g. `fields/Status eq 'Open'`, needs the header
  `Prefer: HonorNonIndexedQueriesWarningMayFailRandomly` for columns without an index.
- **Large lists:** `maxPages` limits the pages of 500 items; `http.request` reads at most
  10,000 items.
- **OneDrive or another site:** the same connection serves other Graph requests whose
  application permissions it has, e.g. `{{ connection.site }}/drives` for the document
  libraries of the site.
