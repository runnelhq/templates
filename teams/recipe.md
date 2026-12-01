# Microsoft Teams

Posts a message as a card to a Teams channel – through a workflow webhook of the Teams
*Workflows* app (template “Post to a channel when a webhook request is received”). The
workflow `{name}` acts as a connector: other workflows call it, e.g. on a failure link.

## What it creates

- `connections/{name}.yaml` – an `http` connection that adds the signature `sig` of the
  webhook address as a secret.
- `workflows/{name}.workflow.yaml` – posts a card with the parameters `TITLE` and `TEXT`.
- `workflows/{name}-on-failure.workflow.yaml` – an example of a caller: when its step
  `work` fails, the channel gets a message and the run still ends as failed.

```yaml file=connections/{name}.yaml
# The webhook address of a Teams channel; the signature sig is a secret.
kind: Connection
apiVersion: runnel/v1
name: "{name}"
description: Workflow webhook of a Teams channel
type: http
with:
  baseUrl: ${TEAMS_URL}
  auth: apiKey
  apiKeyIn: query
  apiKeyName: sig
  apiKey: ${secret:TEAMS_SIG}
```

```yaml file=workflows/{name}.workflow.yaml
# Posts a card with a title and a text to the channel. Other workflows call it with
# core.run-workflow, e.g. on a failure link (see {name}-on-failure.workflow.yaml).
#   runnel run --param TITLE="Import done" --param TEXT="1.234 rows" workflows/{name}.workflow.yaml
kind: Workflow
apiVersion: runnel/v1
name: "{name}"
parameters:
  - name: TITLE
    required: true
  - name: TEXT
    default: ""
actions:
  - id: start
    type: core.start
  - id: post
    type: http.request
    with:
      connection: "{name}"
      method: POST
      url: ${TEAMS_URL}          # the full address; the connection adds the signature
      body:
        type: message
        attachments:
          - contentType: application/vnd.microsoft.card.adaptive
            content:
              $schema: http://adaptivecards.io/schemas/adaptive-card.json
              type: AdaptiveCard
              version: "1.4"
              body:
                - { type: TextBlock, text: "${TITLE}", weight: Bolder, size: Medium, wrap: true }
                - { type: TextBlock, text: "${TEXT}", wrap: true }
      timeout: 30s
links:
  - { from: start, to: post }
```

```yaml file=workflows/{name}-on-failure.workflow.yaml
# Example of a caller: if "work" fails, the channel gets a message, and the run still
# ends as failed. Replace "work" with your own actions.
kind: Workflow
apiVersion: runnel/v1
name: "{name}-on-failure"
actions:
  - id: start
    type: core.start
  - id: work
    type: core.check
    with:
      condition: "{{ false }}"
      message: Something went wrong
  - id: tell-teams
    type: core.run-workflow
    with:
      workflow: workflows/{name}.workflow.yaml
      params:
        TITLE: "Run {{ run.id }} failed"
        TEXT: "{{ results.work.error }}"
  - id: failed
    type: core.abort
links:
  - { from: start, to: work }
  - { from: work, to: tell-teams, when: failure }
  - { from: tell-teams, to: failed, when: always }
```

The action names the full address (`url: ${TEAMS_URL}`) because the query of the webhook
address must be kept; the connection adds the signature.

## Setup

| Name | Kind | Meaning |
|---|---|---|
| `TEAMS_URL` | Variable | Webhook address from Teams **without** the part `&sig=…`; added to `project.yaml` with an example address to replace |
| `TEAMS_SIG` | Secret | Value of `sig` from the address |

1. In Teams, choose *Workflows* on the channel, create the webhook template and copy the
   address shown. Everything up to `&sig=` becomes `TEAMS_URL`, the value after it
   `TEAMS_SIG`.
2. Set `TEAMS_URL` in `project.yaml`.
3. Set the secret: in the editor on the connection `{name}`, or with
   `runnel secret set TEAMS_SIG`.

The signature is a credential: anyone with the full address can post to the channel.
That is why it is a secret in the connection, not in the workflow.

## Try it

Run the workflow in the editor with the parameter `TITLE`, or in the project folder:

```powershell
runnel run --param TITLE="Import done" --param TEXT="1.234 rows" workflows/{name}.workflow.yaml
```

The card appears in the channel. `workflows/{name}-on-failure.workflow.yaml` sends
“Run … failed” and ends as failed.

## Adapt it

- The card is an [Adaptive Card](https://adaptivecards.io/designer/); add elements under
  `content.body`. A message may be at most 28 KB.
- To report failed runs of the whole project, call `workflows/{name}.workflow.yaml` from
  the error workflow in `settings.onError` (see the template “Error handling”).
