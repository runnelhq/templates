# Watch a folder

Processes each new CSV file in a folder as soon as it arrives – while `runnel serve` or
the Windows service runs. A file trigger starts a workflow for each file; the workflow
processes it with a pipeline and moves it to `done/`, or to `error/` if processing
failed.

## What it creates

- `triggers/{name}.yaml` – a file trigger on `inbox/{name}` for `*.csv`. It is created
  **switched off** (`enabled: false`).
- `workflows/{name}.workflow.yaml` – processes the file in the parameter `FILE` and
  moves it to `inbox/{name}/done/`; on a failure it moves it to `inbox/{name}/error/`
  and the run fails, so it shows in the run history.
- `pipelines/{name}.pipeline.yaml` – the processing: reads the file and appends its rows
  to `out/{name}.csv`, with the file name in the column `file`. Replace it with your own.

```yaml file=triggers/{name}.yaml
# Starts the workflow for each new CSV file in inbox/{name} while the server or the
# Windows service runs. A file counts once it is unchanged over two looks into the
# folder. Subfolders (done, error) are not watched.
# Created switched off: set enabled: true once the workflow fits your files.
kind: Trigger
apiVersion: runnel/v1
name: "{name}"
description: Each new CSV file in inbox/{name}
type: file
enabled: false
target: workflows/{name}.workflow.yaml
with:
  folder: inbox/{name}     # relative to the project, or absolute, e.g. \\server\share\in
  pattern: "*.csv"         # case is ignored
  param: FILE              # gets the path of the file
  existing: process        # files already there when the server starts
```

```yaml file=workflows/{name}.workflow.yaml
# Processes one file: the pipeline reads it and appends its rows to out/{name}.csv.
# Afterwards the file is moved to inbox/{name}/done, or to inbox/{name}/error if
# processing failed; then the run fails, so the error shows in the run history.
# Started by triggers/{name}.yaml; on its own:
#   runnel run --param FILE=inbox/{name}/orders.csv workflows/{name}.workflow.yaml
kind: Workflow
apiVersion: runnel/v1
name: "{name}"
parameters:
  - name: FILE
    description: Path of the new file
    required: true
outputs:
  - name: ROWS
    type: int
    value: "{{ results.process.output.transforms.write.written }}"
actions:
  - id: start
    type: core.start
  - id: done-folder
    type: file.mkdir
    with:
      path: inbox/{name}/done
  - id: error-folder
    type: file.mkdir
    with:
      path: inbox/{name}/error
  - id: out
    type: file.mkdir
    with:
      path: out
  - id: process
    type: core.run-pipeline
    with:
      pipeline: pipelines/{name}.pipeline.yaml
      params:
        FILE: ${FILE}
  - id: done
    type: file.move
    with:
      source: ${FILE}
      target: inbox/{name}/done/
      ifExists: replace
  - id: report
    type: core.log
    with:
      message: "${FILE}: {{ results.process.output.transforms.write.written }} rows, moved to inbox/{name}/done"
  - id: failed
    type: file.move
    with:
      source: ${FILE}
      target: inbox/{name}/error/
      ifExists: replace
  - id: abort
    type: core.abort
    with:
      message: "${FILE} could not be processed and was moved to inbox/{name}/error: {{ results.process.error }}"
links:
  - { from: start, to: done-folder }
  - { from: done-folder, to: error-folder }
  - { from: error-folder, to: out }
  - { from: out, to: process }
  - { from: process, to: done }
  - { from: done, to: report }
  - { from: process, to: failed, when: failure }
  - { from: failed, to: abort, when: always }
```

```yaml file=pipelines/{name}.pipeline.yaml
# Reads one CSV file (separated by ";") and appends its rows to out/{name}.csv, with the
# name of the file in the column file. Replace the steps in between with your own.
kind: Pipeline
apiVersion: runnel/v1
name: "{name}"
parameters:
  - name: FILE
    description: CSV file to process
    required: true
transforms:
  - id: read
    type: csv.input
    with:
      path: ${FILE}
      delimiter: ";"
  - id: source
    type: core.constant
    with:
      fields:
        - { name: file, value: "{{ basename(params.FILE) }}" }
  - id: write
    type: csv.output
    with:
      path: out/{name}.csv
      delimiter: ";"
      ifExists: append
links:
  - { from: read, to: source }
  - { from: source, to: write }
```

A file counts once it is unchanged over two looks into the folder (every 10 seconds by
default), so files that are still being copied are not read half-written. The
subfolders `done` and `error` are not watched.

## Setup

1. Adapt the pipeline to your files (delimiter, fields, target).
2. If the files arrive elsewhere, change `folder` in the trigger, e.g. to a share
   `\\server\share\in`; the account of the Windows service needs access to it.
3. Switch the trigger on: `enabled: true` in `triggers/{name}.yaml` (or the switch in the
   editor).

## Try it

Without the server, run the workflow for one file. Save this as `inbox/{name}/orders.csv`:

```text
nr;amount
1;10
2;20
```

```powershell
runnel run --param FILE=inbox/{name}/orders.csv workflows/{name}.workflow.yaml
```

The rows are in `out/{name}.csv`, the file in `inbox/{name}/done/`. With the trigger
switched on, start `runnel serve` and copy CSV files into `inbox/{name}`: each one is
processed within about 20 seconds.

## Adapt it

- `existing: ignore` in the trigger processes only files that arrive after the start.
- `mode: batch` starts one run for all new files of a look; `FILE` then gets the paths as
  a JSON list.
- To be told about failed files, add an error workflow (template “Error handling”).
