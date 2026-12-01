# GitHub issues

Reads all open issues of a repository page by page through the
[GitHub REST API](https://docs.github.com/en/rest) and creates a new issue when needed –
e.g. when a nightly import fails. Signs in with a personal access token.

## What it creates

- `connections/{name}.yaml` – an `http` connection to the API with the token as bearer.
- `workflows/{name}-open-issues.workflow.yaml` – reads all open issues of the repository
  `REPO` and logs them; their number is the output `COUNT`.
- `workflows/{name}-create-issue.workflow.yaml` – creates an issue with `TITLE` and
  `BODY`; a connector for other workflows, with `NUMBER` and `URL` as outputs.

```yaml file=connections/{name}.yaml
kind: Connection
apiVersion: runnel/v1
name: "{name}"
description: GitHub REST API with a token
type: http
with:
  baseUrl: ${GITHUB_URL}
  auth: bearer
  token: ${secret:GITHUB_TOKEN}
  headers:
    Accept: application/vnd.github+json
    X-GitHub-Api-Version: "2022-11-28"
```

```yaml file=workflows/{name}-open-issues.workflow.yaml
# Reads all open issues of a repository, page by page (GitHub names the next page in
# the header Link), and logs them.
#   runnel run --param REPO=owner/name workflows/{name}-open-issues.workflow.yaml
kind: Workflow
apiVersion: runnel/v1
name: "{name}-open-issues"
parameters:
  - name: REPO
    description: Repository as owner/name
    required: true
outputs:
  - name: COUNT
    type: int
    value: "{{ results.fetch.output.count }}"
actions:
  - id: start
    type: core.start
  - id: fetch
    type: http.request
    with:
      connection: "{name}"
      url: repos/${REPO}/issues
      query:
        state: open
      paginate:
        style: link
        size: 100
        sizeParam: per_page
      timeout: 30s
  - id: report
    type: core.log
    forEach: "{{ results.fetch.output.items }}"
    with:
      message: "#{{ row.number }} {{ row.title }}"
links:
  - { from: start, to: fetch }
  - { from: fetch, to: report, when: "{{ results.fetch.output.count > 0 }}" }
```

```yaml file=workflows/{name}-create-issue.workflow.yaml
# Creates an issue; other workflows call it with core.run-workflow.
#   runnel run --param REPO=owner/name --param TITLE="Import failed" workflows/{name}-create-issue.workflow.yaml
kind: Workflow
apiVersion: runnel/v1
name: "{name}-create-issue"
parameters:
  - name: REPO
    description: Repository as owner/name
    required: true
  - name: TITLE
    required: true
  - name: BODY
    default: Created by Runnel
outputs:
  - name: NUMBER
    type: int
    value: "{{ results.create.output.body.number }}"
  - name: URL
    value: "{{ results.create.output.body.html_url }}"
actions:
  - id: start
    type: core.start
  - id: create
    type: http.request
    with:
      connection: "{name}"
      method: POST
      url: repos/${REPO}/issues
      body:
        title: "${TITLE}"
        body: "${BODY}"
links:
  - { from: start, to: create }
```

GitHub names the next page in the `Link` header, hence `style: link`.

## Setup

| Name | Kind | Meaning |
|---|---|---|
| `GITHUB_TOKEN` | Secret | Fine-grained personal access token with read access to issues (to create: write access) |
| `GITHUB_URL` | Variable | Base address of the API; added to `project.yaml` with `https://api.github.com/` |

Set the secret in the editor on the connection `{name}`, or with
`runnel secret set GITHUB_TOKEN`.

## Try it

Run the workflows in the editor with the parameter `REPO`, or in the project folder:

```powershell
runnel run --param REPO=owner/name workflows/{name}-open-issues.workflow.yaml
runnel run --param REPO=owner/name --param TITLE="Import failed" workflows/{name}-create-issue.workflow.yaml
```

## Adapt it

- Other endpoints such as `repos/${REPO}/pulls` or `repos/${REPO}/releases` use the same
  connection and pagination.
- For GitHub Enterprise Server, set `GITHUB_URL` to `https://<host>/api/v3/`.
- `maxItems` (default 10,000) limits the issues read; more is an error.
- Public repositories work without a token at far fewer requests per hour – then omit
  `auth` and `token` in the connection.
