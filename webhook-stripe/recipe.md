# Webhook: Stripe

Receive payment events from Stripe, e.g. a successful payment – only with a valid and
recent signature. The trigger refuses other calls with `401` before a run starts. Runnel
has no Stripe provider built in: `auth.hmac` is a generic method, and this recipe shows
the settings that match Stripe's
[webhook documentation](https://docs.stripe.com/webhooks#verify-events)
(`Stripe-Signature: t=…,v1=…`, HMAC-SHA256 over `<t>.<body>`, hexadecimal).

## What it creates

- `triggers/{name}.yaml` – an HTTP trigger on `POST /hooks/{name}` that checks the
  signature and its time. It is created **switched off** (`enabled: false`).
- `workflows/{name}.workflow.yaml` – the workflow the trigger starts; it logs the event
  and the object it is about.

```yaml file=triggers/{name}.yaml
# Stripe sends Stripe-Signature: t=<unix seconds>,v1=<hex>[,v1=…]. It signs
# "<t>.<body>" with HMAC-SHA256 and the signing secret of the endpoint. Requests older
# than maxAge (default 5m) are refused, like those without a valid signature: 401.
# Created switched off: set enabled: true once the secret is set.
kind: Trigger
apiVersion: runnel/v1
name: "{name}"
description: Payment events from Stripe, only with a valid and recent signature
type: http
enabled: false
target: workflows/{name}.workflow.yaml
with:
  method: POST
  path: /hooks/{name}
  auth:
    hmac:
      secret: ${secret:STRIPE_WEBHOOK_SECRET}
      header: Stripe-Signature
      key: v1
      payload: "{timestamp}.{body}"
      timestamp:
        key: t
```

```yaml file=workflows/{name}.workflow.yaml
# Started by triggers/{name}.yaml: request.body is the event; type names it
# (e.g. payment_intent.succeeded), data.object the object it is about.
kind: Workflow
apiVersion: runnel/v1
name: "{name}"
actions:
  - id: start
    type: core.start
  - id: report
    type: core.log
    with:
      message: "{{ request?.body?.type ?? 'event' }}: {{ request?.body?.data?.object?.id ?? '?' }} {{ request?.body?.data?.object?.amount ?? '' }} {{ request?.body?.data?.object?.currency ?? '' }}"
links:
  - { from: start, to: report }
```

`payload: "{timestamp}.{body}"` reproduces the text Stripe signs; `timestamp: { key: t }`
takes the time from the same header. Runnel refuses calls more than `maxAge` (default
5 minutes) off the server's clock with `401`.

## Setup

| Name | Kind | Meaning |
|---|---|---|
| `STRIPE_WEBHOOK_SECRET` | Secret | The endpoint's *Signing secret* in the Stripe dashboard under *Developers → Webhooks* on the endpoint, complete with `whsec_` at the start. |

1. In Stripe, add the endpoint with the trigger's address, e.g.
   `https://runnel.example.com:7301/hooks/{name}`, and the events you need.
2. Set the secret: in the editor where the Problems tab asks for it, or with
   `runnel secret set STRIPE_WEBHOOK_SECRET`.
3. Switch the trigger on: `enabled: true` in `triggers/{name}.yaml` (or the switch in the
   editor).

## Try it

Start the server with the trigger switched on, then send a signed call (Bash):

```bash
export STRIPE_WEBHOOK_SECRET=whsec_example   # the value you set as secret
body='{"id": "evt_test", "type": "payment_intent.succeeded", "data": {"object": {"id": "pi_test", "amount": 4990, "currency": "eur"}}}'
t=$(date +%s)
sig=$(printf '%s' "$t.$body" | openssl dgst -sha256 -hmac "$STRIPE_WEBHOOK_SECRET" | sed 's/^.* //')
curl -X POST -H "Content-Type: application/json" \
  -H "Stripe-Signature: t=$t,v1=$sig" -d "$body" http://127.0.0.1:7301/hooks/{name}
# 202; with t from 10 minutes ago: 401
```

## Adapt it

- `key: v1` reads the header as a list `t=…,v1=…`; while the secret is rolled, Stripe
  sends two `v1` signatures for a while – one matching is enough.
- The event is in `request.body.type` (e.g. `payment_intent.succeeded`, `invoice.paid`),
  the object in `request.body.data.object`. Stripe retries deliveries without a `2xx` for
  up to three days; `request.body.id` identifies duplicates.
- On the network the listener belongs behind TLS:
  `runnel serve --triggers 0.0.0.0:7301 --triggers-cert … --triggers-key …` with a
  publicly trusted certificate; `--triggers-tls auto` is enough for tests in your own
  network.
