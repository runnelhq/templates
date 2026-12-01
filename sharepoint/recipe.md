# SharePoint files (Microsoft Graph)

Downloads ZIP files from a SharePoint Online document library, unpacks them and appends
the CSV files inside to one file. The recipe shows OAuth2 sign-in with client credentials
and downloading with `saveTo` through
[Microsoft Graph](https://learn.microsoft.com/en-us/graph/api/driveitem-get-content).

## What it creates

- `connections/{name}.yaml` – an `http` connection to Microsoft Graph with OAuth2 client
  credentials; Runnel fetches the token and keeps it until shortly before it expires.
- `workflows/{name}.workflow.yaml` – runs `{name}-file` for each path in the parameter
  `PATHS` (a JSON list), one after the other, and logs the rows written.
- `workflows/{name}-file.workflow.yaml` – downloads one ZIP file to `inbox/{name}/`,
  unpacks its CSV files and reads each of them with the pipeline.
- `pipelines/{name}.pipeline.yaml` – appends the rows of one CSV file to `out/{name}.csv`
  and returns them to the workflow.

```yaml file=connections/{name}.yaml
# Needs an application registered in Microsoft Entra with the application permission
# Sites.Selected (access granted per site, recommended) or Files.Read.All.
kind: Connection
apiVersion: runnel/v1
name: "{name}"
description: SharePoint Online over Microsoft Graph
type: http
with:
  baseUrl: ${GRAPH_URL}
  auth: oauth2
  tokenUrl: ${GRAPH_TOKEN_URL}
  clientId: ${GRAPH_CLIENT_ID}
  clientSecret: ${secret:GRAPH_CLIENT_SECRET}
  scope: https://graph.microsoft.com/.default
```

```yaml file=workflows/{name}.workflow.yaml
# Downloads ZIP files from several SharePoint Online paths, unpacks them and reads the
# CSV files they hold: one run of {name}-file.workflow.yaml per path (forEach),
# one after the other, since all of them append to out/{name}.csv.
#   runnel run -v workflows/{name}.workflow.yaml
#   runnel run -v --param 'PATHS=["Exports/2026/orders-north.zip"]' workflows/{name}.workflow.yaml
kind: Workflow
apiVersion: runnel/v1
name: "{name}"
parameters:
  - name: PATHS
    type: json
    description: Paths of the ZIP files in the document library of the site
    default: '["Exports/orders-north.zip", "Exports/orders-south.zip"]'
outputs:
  - name: ROWS
    type: int
    value: "{{ sum(map(results.files.output.items, .output.ROWS)) }}"
actions:
  - id: start
    type: core.start
  - id: prepare
    type: file.mkdir
    with:
      path: out
  - id: clear
    type: file.delete
    with:
      path: out/{name}.csv
  - id: files
    type: core.run-workflow
    forEach: "{{ params.PATHS }}"
    with:
      workflow: workflows/{name}-file.workflow.yaml
      params:
        PATH: "{{ row }}"
  - id: report
    type: core.log
    with:
      message: "{{ len(params.PATHS) }} files, {{ sum(map(results.files.output.items, .output.ROWS)) }} rows written to out/{name}.csv"
links:
  - { from: start, to: prepare }
  - { from: prepare, to: clear }
  - { from: clear, to: files }
  - { from: files, to: report }
```

```yaml file=workflows/{name}-file.workflow.yaml
# One ZIP file from SharePoint Online, called by {name}.workflow.yaml:
# download it with http.request and saveTo (Graph answers /content with a redirect to the
# download; the token does not go along), unpack the CSV files, read each of them.
#   runnel run -v --param PATH=Exports/orders-north.zip workflows/{name}-file.workflow.yaml
kind: Workflow
apiVersion: runnel/v1
name: "{name}-file"
parameters:
  - name: PATH
    description: Path of the ZIP file in the document library, e.g. Exports/orders-north.zip
    required: true
outputs:
  - name: ROWS
    type: int
    value: "{{ sum(map(results.read.output.items, len(.output.records))) }}"
actions:
  - id: start
    type: core.start
  - id: download
    type: http.request
    with:
      connection: "{name}"
      url: "sites/${SHAREPOINT_SITE}/drive/root:/${PATH}:/content"
      saveTo: inbox/{name}/${PATH}
      timeout: 10m
  - id: unpack
    type: archive.extract
    with:
      source: "{{ results.download.output.path }}"
      target: inbox/{name}/unpacked/${PATH}
      pattern: "*.csv"
      ifExists: replace
  - id: read
    type: core.run-pipeline
    forEach: "{{ results.unpack.output }}"
    with:
      pipeline: pipelines/{name}.pipeline.yaml
      params:
        FILE: "{{ row }}"
links:
  - { from: start, to: download }
  - { from: download, to: unpack }
  - { from: unpack, to: read }
```

```yaml file=pipelines/{name}.pipeline.yaml
# Reads one CSV file of a ZIP from SharePoint and appends its rows to out/{name}.csv;
# the rows also go back to the workflow (core.to-result).
kind: Pipeline
apiVersion: runnel/v1
name: "{name}"
parameters:
  - name: FILE
    description: Unpacked CSV file
    required: true
transforms:
  - id: read
    type: csv.input
    with:
      path: ${FILE}
      delimiter: ";"
  - id: write
    type: csv.output
    with:
      path: out/{name}.csv
      delimiter: ";"
      ifExists: append
  - id: result
    type: core.to-result
links:
  - { from: read, to: write }
  - { from: read, to: result }
```

Graph answers `…:/content` with a redirect to the download; the token does not go along
to another host. `saveTo` writes the response straight into a file; its path is in
`output.path`.

## Setup

| Name | Kind | Meaning |
|---|---|---|
| `GRAPH_TENANT` | Variable | Tenant, e.g. `contoso.onmicrosoft.com` |
| `GRAPH_CLIENT_ID` | Variable | Application (client) ID of the registered application |
| `SHAREPOINT_SITE` | Variable | Site as `host:/path:`, e.g. `contoso.sharepoint.com:/sites/Finance:` |
| `GRAPH_URL`, `GRAPH_TOKEN_URL` | Variable | Addresses of Graph and of the token; the defaults fit Microsoft's public cloud |
| `GRAPH_CLIENT_SECRET` | Secret | Client secret of the application |

1. Register an application in Microsoft Entra and give it the application permission
   `Sites.Selected` (access granted per site, recommended) or `Files.Read.All`; create a
   client secret.
2. Replace the example values of `GRAPH_TENANT`, `GRAPH_CLIENT_ID` and `SHAREPOINT_SITE`
   in `project.yaml`.
3. Set the secret in the editor on the connection `{name}`, or with
   `runnel secret set GRAPH_CLIENT_SECRET`.

## Try it

Run the workflow in the editor with your paths in `PATHS`, or in the project folder:

```powershell
runnel run -v --param 'PATHS=["Exports/2026/orders-north.zip"]' workflows/{name}.workflow.yaml
```

The rows of all CSV files are in `out/{name}.csv`; the output `ROWS` counts them.

## Adapt it

- The file paths are in the parameter `PATHS` (JSON list), relative to the site's
  document library.
- For other file types, drop the unpack step and call the pipeline directly with
  `results.download.output.path`.
- Other Graph endpoints (mail, Teams, users) use the same connection; lists with
  `paginate: { style: url, next: "@odata.nextLink", items: value }`.
