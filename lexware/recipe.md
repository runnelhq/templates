# Lexware Office contacts

Reads all contacts from Lexware Office (formerly lexoffice) through its public API at
`https://api.lexware.io/v1/`. The recipe shows page-number pagination and handling the
API's rate limit. Signs in with an API key.

## What it creates

- `connections/{name}.yaml` – an `http` connection to the API with the key as bearer.
- `workflows/{name}-contacts.workflow.yaml` – reads all contacts page by page and logs
  how many there are; their number is the output `COUNT`.

```yaml file=connections/{name}.yaml
kind: Connection
apiVersion: runnel/v1
name: "{name}"
description: Lexware Office public API with an API key
type: http
with:
  baseUrl: ${LEXWARE_URL}
  auth: bearer
  token: ${secret:LEXWARE_API_KEY}
  headers:
    Accept: application/json
```

```yaml file=workflows/{name}-contacts.workflow.yaml
# Reads all contacts page by page (page from 0, up to 250 per page; the list is in
# "content"). The API allows about 2 requests per second: Runnel waits when it
# answers 429 with Retry-After, retry repeats the whole request otherwise.
#   runnel run workflows/{name}-contacts.workflow.yaml
kind: Workflow
apiVersion: runnel/v1
name: "{name}-contacts"
outputs:
  - name: COUNT
    type: int
    value: "{{ results.fetch.output.count }}"
actions:
  - id: start
    type: core.start
  - id: fetch
    type: http.request
    retry: { attempts: 3, backoff: 2s, strategy: exponential }
    with:
      connection: "{name}"
      url: contacts
      paginate:
        style: page
        items: content
        param: page
        start: 0
        size: 250
        sizeParam: size
      timeout: 30s
  - id: report
    type: core.log
    with:
      message: "{{ results.fetch.output.count }} contacts on {{ results.fetch.output.pages }} page(s)"
links:
  - { from: start, to: fetch }
  - { from: fetch, to: report }
```

## Setup

| Name | Kind | Meaning |
|---|---|---|
| `LEXWARE_API_KEY` | Secret | API key from the Lexware Office settings (“Public API”) |
| `LEXWARE_URL` | Variable | Base address of the API; added to `project.yaml` with `https://api.lexware.io/v1/` |

Set the secret in the editor on the connection `{name}`, or with
`runnel secret set LEXWARE_API_KEY`.

## Try it

Run the workflow in the editor, or in the project folder:

```powershell
runnel run workflows/{name}-contacts.workflow.yaml
```

## Adapt it

- Contacts are in `content` per page; pages count from `0`, up to 250 entries per page.
- The API allows about 2 requests per second and answers `429` above that. If it sends
  `Retry-After`, Runnel waits; otherwise `retry` repeats the request with growing delays.
- Other lists follow the same pattern, e.g. vouchers via `voucherlist`.
- Host, paging and rate limit come from several matching sources; please check them in
  the official documentation (developers.lexware.io) before use.
