# HubSpot contacts

Reads all contacts from the HubSpot CRM and creates new contacts through the
[HubSpot CRM API v3](https://developers.hubspot.com/docs/api/crm/contacts). Signs in
with the access token of a private app.

## What it creates

- `connections/{name}.yaml` – an `http` connection to the API with the token as bearer.
- `workflows/{name}-contacts.workflow.yaml` – reads all contacts page by page and logs
  their e-mail addresses; their number is the output `COUNT`.
- `workflows/{name}-create-contact.workflow.yaml` – creates a contact from `EMAIL`,
  `FIRSTNAME` and `LASTNAME`; a connector for other workflows with the ID as output.

```yaml file=connections/{name}.yaml
kind: Connection
apiVersion: runnel/v1
name: "{name}"
description: HubSpot CRM API with a private app token
type: http
with:
  baseUrl: ${HUBSPOT_URL}
  auth: bearer
  token: ${secret:HUBSPOT_TOKEN}
```

```yaml file=workflows/{name}-contacts.workflow.yaml
# Reads all contacts with the cursor of HubSpot (paging.next.after) and logs their e-mail.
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
    with:
      connection: "{name}"
      url: crm/v3/objects/contacts
      query:
        properties: email,firstname,lastname
      paginate:
        style: cursor
        items: results
        next: paging.next.after
        param: after
        size: 100
        sizeParam: limit
      timeout: 30s
  - id: report
    type: core.log
    with:
      message: "{{ results.fetch.output.count }} contacts: {{ join(map(results.fetch.output.items, #.properties.email), ', ') }}"
links:
  - { from: start, to: fetch }
  - { from: fetch, to: report }
```

```yaml file=workflows/{name}-create-contact.workflow.yaml
# Creates a contact and returns its id; a connector for other workflows.
#   runnel run --param EMAIL=ada@example.com --param FIRSTNAME=Ada workflows/{name}-create-contact.workflow.yaml
kind: Workflow
apiVersion: runnel/v1
name: "{name}-create-contact"
parameters:
  - name: EMAIL
    required: true
  - name: FIRSTNAME
    default: ""
  - name: LASTNAME
    default: ""
outputs:
  - name: ID
    value: "{{ results.create.output.body.id }}"
actions:
  - id: start
    type: core.start
  - id: create
    type: http.request
    with:
      connection: "{name}"
      method: POST
      url: crm/v3/objects/contacts
      body:
        properties:
          email: "${EMAIL}"
          firstname: "${FIRSTNAME}"
          lastname: "${LASTNAME}"
links:
  - { from: start, to: create }
```

HubSpot returns the next page's cursor in `paging.next.after` and expects it as the
query parameter `after`, hence `style: cursor`. On the last page `paging.next` is
missing.

## Setup

| Name | Kind | Meaning |
|---|---|---|
| `HUBSPOT_TOKEN` | Secret | Access token of a private app with the scopes `crm.objects.contacts.read` and `.write` |
| `HUBSPOT_URL` | Variable | Base address of the API; added to `project.yaml` with `https://api.hubapi.com/` |

Set the secret in the editor on the connection `{name}`, or with
`runnel secret set HUBSPOT_TOKEN`.

## Try it

Run the workflows in the editor, or in the project folder:

```powershell
runnel run workflows/{name}-contacts.workflow.yaml
runnel run --param EMAIL=ada@example.com --param FIRSTNAME=Ada workflows/{name}-create-contact.workflow.yaml
```

## Adapt it

- Read more properties via `query.properties` or write them under `body.properties`.
- Companies and deals work the same: `crm/v3/objects/companies`, `crm/v3/objects/deals`.
- If an e-mail already exists, HubSpot answers `409`. With `failOnError: false` and a
  link conditioned on `result.output.status` this can be handled.
