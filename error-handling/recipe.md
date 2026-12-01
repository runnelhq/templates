# Error handling

Shows the two ways to handle errors in Runnel: a **failure link** handles an error
inside the run, e.g. to clean up, and an **error workflow** (`settings.onError`) reports
a failed run afterwards – with what failed, where and why.

## What it creates

- `workflows/{name}.workflow.yaml` – does its work in the step `work`; when it fails,
  the link `when: failure` leads to `clean-up`, and `failed` ends the run as failed.
  `settings.onError` names the error workflow. The parameter `FAIL` lets `work` fail.
- `workflows/{name}-on-error.workflow.yaml` – the error workflow: it gets the
  `FAILED_…` parameters and logs them as an error.

```yaml file=workflows/{name}.workflow.yaml
# Two ways to handle errors:
# - The failure link from "work" to "clean-up" handles the error inside the run, e.g. to
#   remove half-written files; "failed" then ends the run as failed anyway.
# - settings.onError names a workflow that Runnel starts after a failed run of this
#   workflow (from a trigger, the Windows service or runnel run; not from the editor).
#   runnel run workflows/{name}.workflow.yaml
#   runnel run --param FAIL=true workflows/{name}.workflow.yaml
kind: Workflow
apiVersion: runnel/v1
name: "{name}"
parameters:
  - name: FAIL
    type: bool
    description: true lets the step "work" fail, to try the error handling
    default: "false"
settings:
  onError: workflows/{name}-on-error.workflow.yaml
actions:
  - id: start
    type: core.start
  - id: work
    type: core.check
    with:
      condition: "{{ !params.FAIL }}"
      message: The work failed
  - id: done
    type: core.log
    with:
      message: The work is done
  - id: clean-up
    type: core.log
    with:
      level: warning
      message: "Cleaning up after: {{ results.work.error }}"
  - id: failed
    type: core.abort
    with:
      message: "{{ results.work.error }}"
links:
  - { from: start, to: work }
  - { from: work, to: done }
  - { from: work, to: clean-up, when: failure }
  - { from: clean-up, to: failed, when: always }
```

```yaml file=workflows/{name}-on-error.workflow.yaml
# Error workflow: Runnel starts it after a run of workflows/{name}.workflow.yaml failed
# (settings.onError there) and passes the FAILED_… parameters declared here, as text.
# To use it for all workflows of the project, name it in project.yaml:
#   settings:
#     onError: workflows/{name}-on-error.workflow.yaml
# Try it by hand:
#   runnel run --param FAILED_ERROR=boom workflows/{name}-on-error.workflow.yaml
kind: Workflow
apiVersion: runnel/v1
name: "{name}-on-error"
description: Reports a failed run
parameters:
  - name: FAILED_PATH
    description: The workflow or pipeline that failed, relative to the project
  - name: FAILED_ACTION
    description: The action that failed
  - name: FAILED_ERROR
    description: The error of the failed run
  - name: FAILED_RUN
    description: ID of the failed run; empty if it failed before it started
  - name: FAILED_TRIGGER
    description: What started the failed run
actions:
  - id: start
    type: core.start
  - id: report
    type: core.log
    with:
      level: error
      message: "${FAILED_PATH} failed in ${FAILED_ACTION} (run ${FAILED_RUN}, ${FAILED_TRIGGER}): ${FAILED_ERROR}"
links:
  - { from: start, to: report }
```

Runnel starts the error workflow after a failed run from a trigger, the Windows service
or `runnel run` – not after runs started in the editor. It passes only the `FAILED_…`
parameters the error workflow declares: `FAILED_RUN`, `FAILED_PATH`, `FAILED_NAME`,
`FAILED_ACTION`, `FAILED_ERROR`, `FAILED_TRIGGER`, `FAILED_STARTED` and
`FAILED_FINISHED`.

## Setup

Nothing is needed. Replace `work` with your own steps and keep the failure link on the
step whose errors you want to handle.

## Try it

In the project folder:

```powershell
runnel run workflows/{name}.workflow.yaml
runnel run --param FAIL=true workflows/{name}.workflow.yaml
```

The first run succeeds. The second logs `Cleaning up after: The work failed`, fails, and
then starts the error workflow, which logs
`workflows/{name}.workflow.yaml failed in work (run …, cli): The work failed`.

## Adapt it

- **For the whole project:** name the error workflow in `project.yaml` under
  `settings: onError:` instead; a workflow can name another one or turn it off with
  `onError: none`.
- **Be told:** add a `mail.send` step to the error workflow (template “Mail with
  attachment”) or call a Teams workflow (template “Microsoft Teams”).
- **Go on despite an error:** `continueOnError: true` on a step lets the run continue
  without a failure link.
