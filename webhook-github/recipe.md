# Webhook: GitHub

Receive push events from GitHub – only with a valid signature. The trigger refuses
other calls with `401` before a run starts. Runnel has no GitHub provider built in:
`auth.hmac` is a generic method, and this recipe shows the settings that match GitHub's
[webhook documentation](https://docs.github.com/en/webhooks/using-webhooks/validating-webhook-deliveries)
(HMAC-SHA256 over the raw body, hexadecimal in `X-Hub-Signature-256` with `sha256=` in
front).

## What it creates

- `triggers/{name}.yaml` – an HTTP trigger on `POST /hooks/{name}` that checks the
  signature. It is created **switched off** (`enabled: false`).
- `workflows/{name}.workflow.yaml` – the workflow the trigger starts; it logs the event,
  the repository and the branch.

```yaml file=triggers/{name}.yaml
# GitHub signs the raw body with HMAC-SHA256 and the secret of the webhook and sends
# X-Hub-Signature-256: sha256=<hex>. Without a valid signature the answer is 401.
# Created switched off: set enabled: true once the secret is set.
kind: Trigger
apiVersion: runnel/v1
name: "{name}"
description: Push events from GitHub, only with a valid signature
type: http
enabled: false
target: workflows/{name}.workflow.yaml
with:
  method: POST
  path: /hooks/{name}
  auth:
    hmac:
      secret: ${secret:GITHUB_WEBHOOK_SECRET}
      header: X-Hub-Signature-256
      prefix: "sha256="
```

```yaml file=workflows/{name}.workflow.yaml
# Started by triggers/{name}.yaml: request.body is the JSON of the event,
# request.headers its headers (X-Github-Event: push, ping, …).
kind: Workflow
apiVersion: runnel/v1
name: "{name}"
actions:
  - id: start
    type: core.start
  - id: report
    type: core.log
    with:
      message: "{{ request?.headers?.['X-Github-Event'] ?? 'event' }} for {{ request?.body?.repository?.full_name ?? 'unknown' }}: {{ request?.body?.ref ?? '' }}"
links:
  - { from: start, to: report }
```

The trigger answers `202` at once (`response: accepted`, the default); GitHub expects an
answer within 10 seconds. The secret appears only as `${secret:…}` and never in the log.

## Setup

| Name | Kind | Meaning |
|---|---|---|
| `GITHUB_WEBHOOK_SECRET` | Secret | You choose it yourself and enter the same value in GitHub: in the repository under *Settings → Webhooks → Add webhook*, field *Secret*. |

1. Set the secret: in the editor where the Problems tab asks for it, or with
   `runnel secret set GITHUB_WEBHOOK_SECRET`.
2. In GitHub, add the webhook with *Content type* `application/json` and the trigger's
   address as *Payload URL*, e.g. `https://runnel.example.com:7301/hooks/{name}`.
3. Switch the trigger on: `enabled: true` in `triggers/{name}.yaml` (or the switch in the
   editor).

## Try it

Start the server with the trigger switched on, then send a signed call (Bash):

```bash
export GITHUB_WEBHOOK_SECRET=example-secret   # the value you set as secret
body='{"ref": "refs/heads/main", "repository": {"full_name": "owner/name"}}'
sig=$(printf '%s' "$body" | openssl dgst -sha256 -hmac "$GITHUB_WEBHOOK_SECRET" | sed 's/^.* //')
curl -X POST -H "Content-Type: application/json" -H "X-GitHub-Event: push" \
  -H "X-Hub-Signature-256: sha256=$sig" -d "$body" http://127.0.0.1:7301/hooks/{name}
# 202; the log shows: push for owner/name: refs/heads/main
```

Without the header or with a changed body the answer is `401`. In GitHub, *Recent
Deliveries* on the webhook shows the `ping` sent when it was added and can redeliver it.

## Adapt it

- Which events arrive is chosen on the webhook in GitHub; the header `X-GitHub-Event`
  names them (`push`, `pull_request`, `ping` when set up). A link with a condition in the
  workflow branches on it.
- GitHub does not retry a delivery by itself. `X-GitHub-Delivery` is a unique ID to
  recognize duplicates.
- Without a timestamp GitHub signs only the body: a captured call could be replayed
  later, so only TLS protects here. On the network the listener belongs behind TLS:
  `runnel serve --triggers 0.0.0.0:7301 --triggers-cert … --triggers-key …` with a
  publicly trusted certificate; `--triggers-tls auto` is enough for tests in your own
  network.
