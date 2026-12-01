# Webhook: Slack

Receive events of a Slack app, e.g. when someone mentions the app in a channel – only
with a valid and recent signature. When the address is set up in Slack, the workflow
answers Slack's check request. Runnel has no Slack provider built in: `auth.hmac` is a
generic method, and this recipe shows the settings that match Slack's
[documentation on verifying requests](https://api.slack.com/authentication/verifying-requests-from-slack)
(HMAC-SHA256 over `v0:<timestamp>:<body>`, hexadecimal in `X-Slack-Signature` with `v0=`
in front, time in `X-Slack-Request-Timestamp`).

## What it creates

- `triggers/{name}.yaml` – an HTTP trigger on `POST /hooks/{name}` that checks the
  signature and its time. It is created **switched off** (`enabled: false`).
- `workflows/{name}.workflow.yaml` – the workflow the trigger starts: it answers the
  check request with the challenge, otherwise `200` at once, and then logs the event.

```yaml file=triggers/{name}.yaml
# Slack signs "v0:<timestamp>:<body>" with HMAC-SHA256 and the signing secret of the app
# and sends X-Slack-Signature: v0=<hex> and X-Slack-Request-Timestamp. Requests older than
# maxAge (default 5m) are refused, like those without a valid signature: 401.
# response: run, because Slack expects the challenge back when the URL is set up.
# Created switched off: set enabled: true once the secret is set.
kind: Trigger
apiVersion: runnel/v1
name: "{name}"
description: Events of a Slack app, only with a valid and recent signature
type: http
enabled: false
target: workflows/{name}.workflow.yaml
with:
  method: POST
  path: /hooks/{name}
  response: run
  timeout: 3s                      # Slack waits 3 seconds for the answer
  auth:
    hmac:
      secret: ${secret:SLACK_SIGNING_SECRET}
      header: X-Slack-Signature
      prefix: "v0="
      payload: "v0:{timestamp}:{body}"
      timestamp:
        header: X-Slack-Request-Timestamp
```

```yaml file=workflows/{name}.workflow.yaml
# Started by triggers/{name}.yaml. When the Request URL is set up, Slack sends
# type url_verification and expects the challenge back; otherwise it gets 200 at once
# and the workflow goes on with the event (event.type, e.g. app_mention).
kind: Workflow
apiVersion: runnel/v1
name: "{name}"
actions:
  - id: start
    type: core.start
  - id: challenge
    type: http.response
    with:
      status: 200
      body: "{{ request?.body?.challenge }}"
  - id: ack
    type: http.response
    with:
      status: 200
  - id: report
    type: core.log
    with:
      message: "{{ request?.body?.event?.type ?? 'event' }} from {{ request?.body?.event?.user ?? '?' }} in {{ request?.body?.event?.channel ?? '?' }}: {{ request?.body?.event?.text ?? '' }}"
links:
  - { from: start, to: challenge, when: "{{ request?.body?.type == 'url_verification' }}" }
  - { from: start, to: ack, when: "{{ request?.body?.type != 'url_verification' }}" }
  - { from: ack, to: report }
```

`payload: "v0:{timestamp}:{body}"` reproduces the text Slack signs. The timestamp is part
of the signature: Runnel refuses calls more than `maxAge` (default 5 minutes) off the
server's clock with `401`. With `response: run` and the default `history: errors`,
successful runs do not stay in the run history; set `history: all` on the trigger for
tests.

## Setup

| Name | Kind | Meaning |
|---|---|---|
| `SLACK_SIGNING_SECRET` | Secret | The app's *Signing Secret* under api.slack.com/apps → app → *Basic Information* → *App Credentials*. |

1. Set the secret: in the editor where the Problems tab asks for it, or with
   `runnel secret set SLACK_SIGNING_SECRET`.
2. Switch the trigger on: `enabled: true` in `triggers/{name}.yaml` (or the switch in the
   editor), and start the server.
3. In the app under *Event Subscriptions*, enter the trigger's address as *Request URL*,
   e.g. `https://runnel.example.com:7301/hooks/{name}`; Slack checks it at once.

## Try it

Start the server with the trigger switched on, then send a signed call (Bash):

```bash
export SLACK_SIGNING_SECRET=example-signing-secret   # the value you set as secret
body='{"type": "event_callback", "event": {"type": "app_mention", "user": "U123", "channel": "C456", "text": "import status?"}}'
t=$(date +%s)
sig=$(printf '%s' "v0:$t:$body" | openssl dgst -sha256 -hmac "$SLACK_SIGNING_SECRET" | sed 's/^.* //')
curl -X POST -H "Content-Type: application/json" -H "X-Slack-Request-Timestamp: $t" \
  -H "X-Slack-Signature: v0=$sig" -d "$body" http://127.0.0.1:7301/hooks/{name}
# 200 at once; with {"type": "url_verification", "challenge": "abc"} the answer is abc
```

## Adapt it

- Which events arrive is chosen in the app under *Event Subscriptions → Subscribe to bot
  events* (e.g. `app_mention`, `message.channels`); the type is in
  `request.body.event.type`.
- Slack expects the answer within 3 seconds and otherwise retries up to three times. So
  `http.response` answers first and the work follows; retries carry the header
  `X-Slack-Retry-Num`.
- On the network the listener belongs behind TLS:
  `runnel serve --triggers 0.0.0.0:7301 --triggers-cert … --triggers-key …` with a
  publicly trusted certificate; `--triggers-tls auto` is enough for tests in your own
  network.
