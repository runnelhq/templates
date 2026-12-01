# Weather (Open-Meteo)

Reads the current temperature and wind speed for a place from the
[Open-Meteo Forecast API](https://open-meteo.com/en/docs). No sign-in – the simplest
recipe to try things out. Open-Meteo is free for non-commercial use.

## What it creates

- `connections/{name}.yaml` – an `http` connection to the API, without sign-in.
- `workflows/{name}.workflow.yaml` – reads the current weather for the place in the
  parameters `LAT`, `LON` and `PLACE` and logs it; the temperature is the output
  `TEMPERATURE`.

```yaml file=connections/{name}.yaml
kind: Connection
apiVersion: runnel/v1
name: "{name}"
description: Open-Meteo weather API, free without sign-in for non-commercial use
type: http
with:
  baseUrl: ${OPEN_METEO_URL}
```

```yaml file=workflows/{name}.workflow.yaml
# Reads the current temperature and wind speed for a place.
#   runnel run workflows/{name}.workflow.yaml
#   runnel run --param LAT=48.14 --param LON=11.58 --param PLACE=München workflows/{name}.workflow.yaml
kind: Workflow
apiVersion: runnel/v1
name: "{name}"
parameters:
  - name: LAT
    description: Latitude
    default: "50.94"
  - name: LON
    description: Longitude
    default: "6.96"
  - name: PLACE
    description: Name of the place for the log
    default: Köln
outputs:
  - name: TEMPERATURE
    type: float
    value: "{{ results.fetch.output.body.current.temperature_2m }}"
actions:
  - id: start
    type: core.start
  - id: fetch
    type: http.request
    with:
      connection: "{name}"
      url: forecast
      query:
        latitude: ${LAT}
        longitude: ${LON}
        current: temperature_2m,wind_speed_10m
        timezone: Europe/Berlin
      timeout: 30s
  - id: report
    type: core.log
    with:
      message: "${PLACE}: {{ results.fetch.output.body.current.temperature_2m }} °C, wind {{ results.fetch.output.body.current.wind_speed_10m }} km/h"
links:
  - { from: start, to: fetch }
  - { from: fetch, to: report }
```

## Setup

| Name | Kind | Meaning |
|---|---|---|
| `OPEN_METEO_URL` | Variable | Base address of the API; added to `project.yaml` with `https://api.open-meteo.com/v1/` |

No account or key is needed.

## Try it

Run the workflow in the editor, or in the project folder:

```powershell
runnel run workflows/{name}.workflow.yaml
runnel run --param LAT=48.14 --param LON=11.58 --param PLACE=München workflows/{name}.workflow.yaml
```

The log shows e.g. `Köln: 7.4 °C, wind 12.3 km/h`.

## Adapt it

- Set `LAT`, `LON` and `PLACE` as parameters or change their defaults.
- Request more values under `current`, e.g. `relative_humidity_2m`; they appear under
  `body.current`.
- For commercial use, observe Open-Meteo's terms.
