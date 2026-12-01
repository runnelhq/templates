# Webhook: Shopify

Receive orders from a Shopify store as soon as they are created – only with a valid
signature. The trigger refuses other calls with `401` before a run starts. Runnel has no
Shopify provider built in: `auth.hmac` is a generic method, and this recipe shows the
settings that match Shopify's
[webhook documentation](https://shopify.dev/docs/apps/build/webhooks/subscribe/https)
(HMAC-SHA256 over the raw body, base64 in `X-Shopify-Hmac-Sha256`).

## What it creates

- `triggers/{name}.yaml` – an HTTP trigger on `POST /hooks/{name}` that checks the
  signature. It is created **switched off** (`enabled: false`).
- `workflows/{name}.workflow.yaml` – the workflow the trigger starts; it logs the topic
  and the order.

```yaml file=triggers/{name}.yaml
# Shopify signs the raw body with HMAC-SHA256 and sends the signature in base64
# in X-Shopify-Hmac-Sha256. Without a valid signature the answer is 401.
# Created switched off: set enabled: true once the secret is set.
kind: Trigger
apiVersion: runnel/v1
name: "{name}"
description: Order events from Shopify, only with a valid signature
type: http
enabled: false
target: workflows/{name}.workflow.yaml
with:
  method: POST
  path: /hooks/{name}
  auth:
    hmac:
      secret: ${secret:SHOPIFY_WEBHOOK_SECRET}
      header: X-Shopify-Hmac-Sha256
      encoding: base64
```

```yaml file=workflows/{name}.workflow.yaml
# Started by triggers/{name}.yaml: X-Shopify-Topic names the event (e.g. orders/create),
# request.body is the order.
kind: Workflow
apiVersion: runnel/v1
name: "{name}"
actions:
  - id: start
    type: core.start
  - id: report
    type: core.log
    with:
      message: "{{ request?.headers?.['X-Shopify-Topic'] ?? 'event' }}: order {{ request?.body?.name ?? '?' }} ({{ request?.body?.id ?? '' }}) over {{ request?.body?.total_price ?? '' }} {{ request?.body?.currency ?? '' }}"
links:
  - { from: start, to: report }
```

The only difference to GitHub is the encoding: `encoding: base64`, without prefix. The
trigger answers `202` at once (`response: accepted`, the default).

## Setup

| Name | Kind | Meaning |
|---|---|---|
| `SHOPIFY_WEBHOOK_SECRET` | Secret | For webhooks from the Shopify admin (*Settings → Notifications → Webhooks*) the key shown there that Shopify signs with; for webhooks of your own app, its client secret. |

1. Set the secret: in the editor where the Problems tab asks for it, or with
   `runnel secret set SHOPIFY_WEBHOOK_SECRET`.
2. In Shopify, create the webhook (e.g. topic *Order creation*, format JSON) with the
   trigger's address, e.g. `https://runnel.example.com:7301/hooks/{name}`.
3. Switch the trigger on: `enabled: true` in `triggers/{name}.yaml` (or the switch in the
   editor).

## Try it

Start the server with the trigger switched on, then send a signed call (Bash):

```bash
export SHOPIFY_WEBHOOK_SECRET=example-webhook-secret   # the value you set as secret
body='{"id": 820982911946154508, "name": "#1001", "total_price": "49.90", "currency": "EUR"}'
sig=$(printf '%s' "$body" | openssl dgst -sha256 -hmac "$SHOPIFY_WEBHOOK_SECRET" -binary | base64)
curl -X POST -H "Content-Type: application/json" -H "X-Shopify-Topic: orders/create" \
  -H "X-Shopify-Hmac-Sha256: $sig" -d "$body" http://127.0.0.1:7301/hooks/{name}
# 202; the log shows: orders/create: order #1001 (820982911946154508) over 49.90 EUR
```

## Adapt it

- The event is in the header `X-Shopify-Topic` (e.g. `orders/create`, `orders/paid`,
  `products/update`); one trigger can take several topics and the workflow branches on it.
- Shopify retries deliveries without a `2xx` several times; `X-Shopify-Webhook-Id`
  identifies duplicates.
- Without a timestamp Shopify signs only the body: a captured call could be replayed
  later, so only TLS protects here. On the network the listener belongs behind TLS:
  `runnel serve --triggers 0.0.0.0:7301 --triggers-cert … --triggers-key …` with a
  publicly trusted certificate; `--triggers-tls auto` is enough for tests in your own
  network.
