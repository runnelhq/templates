# Mail with attachment

Sends a file as an attachment through a mail server (`mail.send` with an `smtp`
connection). If the file is missing, or the mail server refuses the mail, the run fails
with the reason – so a report that was not sent shows in the run history.

## What it creates

- `connections/{name}.yaml` – the mail server: host, encryption, sign-in and sender; the
  password is a secret.
- `workflows/{name}.workflow.yaml` – checks that the file `FILE` exists and sends it to
  `TO` with the subject `SUBJECT`, as text and HTML.

```yaml file=connections/{name}.yaml
# The mail server: replace host, user and from with your own. For Office 365 use
# host: smtp.office365.com with auth: oauth2, tenant, clientId and
# clientSecret: ${secret:NAME}; for a test server on this computer (e.g. Mailpit)
# host: localhost, port: "1025", tls: none, auth: none.
kind: Connection
apiVersion: runnel/v1
name: "{name}"
description: Mail server that sends the mails
type: smtp
with:
  host: smtp.example.com
  tls: starttls
  auth: basic
  user: runnel@example.com
  password: ${secret:SMTP_PASSWORD}
  from: Runnel <runnel@example.com>
  timeout: 30s
```

```yaml file=workflows/{name}.workflow.yaml
# Sends the file FILE as an attachment to TO. If the file is missing (file.exists fails),
# or the mail server refuses the mail, the run fails with the reason.
#   runnel run --param TO=ops@example.com --param FILE=out/report.csv workflows/{name}.workflow.yaml
kind: Workflow
apiVersion: runnel/v1
name: "{name}"
parameters:
  - name: TO
    description: Recipients, separated by commas
    default: ops@example.com
  - name: FILE
    description: File to attach, relative to the project
    default: out/report.csv
  - name: SUBJECT
    description: Subject of the mail
    default: "Report {{ formatDate(today(), 'yyyy-MM-dd') }}"
outputs:
  - name: MESSAGE_ID
    value: "{{ results.send.output.messageId }}"
actions:
  - id: start
    type: core.start
  - id: check
    type: file.exists
    with:
      path: ${FILE}
      include: files
  - id: send
    type: mail.send
    with:
      connection: "{name}"
      to: ${TO}
      subject: "{{ params.SUBJECT }}"
      body: |
        Hello,

        attached is {{ params.FILE }}.
      html: |
        <p>Hello,</p>
        <p>attached is <b>{{ params.FILE }}</b>.</p>
      attachments:
        - ${FILE}
  - id: sent
    type: core.log
    with:
      message: "Sent ${FILE} to ${TO} ({{ results.send.output.size }} bytes)"
  - id: missing
    type: core.abort
    with:
      message: "${FILE} does not exist; nothing was sent"
  - id: failed
    type: core.abort
    with:
      message: "The mail was not sent: {{ results.send.error }}"
links:
  - { from: start, to: check }
  - { from: check, to: send }
  - { from: check, to: missing, when: failure }
  - { from: send, to: sent }
  - { from: send, to: failed, when: failure }
```

## Setup

| Name | Kind | Meaning |
|---|---|---|
| `SMTP_PASSWORD` | Secret | Password of the user that signs in at the mail server |

1. Replace `host`, `user` and `from` in the connection with your mail server; port 587
   with `tls: starttls` is the usual one.
2. Set the secret in the editor on the connection `{name}` (*Test* checks the sign-in),
   or with `runnel secret set SMTP_PASSWORD`.
3. Set the defaults of `TO` and `FILE`, or pass them when the workflow is called.

For Office 365 use `auth: oauth2` with `tenant`, `clientId` and
`clientSecret: ${secret:NAME}` instead of user and password.

## Try it

With a test server on this computer, e.g. [Mailpit](https://mailpit.axllent.org), set
`host: localhost`, `port: "1025"`, `tls: none` and `auth: none` in the connection (and
remove `user` and `password`). Then send any file of the project:

```powershell
runnel run --param FILE=project.yaml workflows/{name}.workflow.yaml
```

The mail with `project.yaml` attached appears at `http://localhost:8025`. Without the
file the run fails with `… does not exist; nothing was sent`.

## Adapt it

- Several attachments: list them under `attachments` (at most 25 MB together).
- Send a report right after it is written: call this workflow with `core.run-workflow`
  and `params: { FILE: out/report.csv }`.
