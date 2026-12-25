# Runnel-Vorlagen

Katalog der Vorlagen für [Runnel](https://github.com/runnelhq/runnel) nach
[ADR 0030 – Vorlagen aus einem Katalog](https://github.com/runnelhq/runnel/blob/main/docs/adr/0030-vorlagen-katalog.md).
Eine Vorlage legt im Editor eine Datei oder eine ganze Lösung (Workflows, Pipelines, Trigger, Connections …) in einem
bestehenden Projekt an; ihr Rezept erklärt, was danach einzustellen ist. Runnel 1.x liest den Stand des Tags `v1`; das
Kochbuch der Website wird aus denselben Rezepten erzeugt.

Vorlagen werden nie ausgeführt, nur als Dateien angelegt. `runnel.exe` enthält keine Vorlagen; `runnel serve` holt den
Katalog über HTTPS und prüft jede Datei gegen die SHA-256 aus `index.json`.

## Vorlagen

| id | Art | Inhalt | minVersion |
|---|---|---|---|
| `csv-to-database` | solution | CSV → Datenbank (`csv.input → core.convert → db.upsert`) | v0.1.0-alpha.23 |
| `watch-folder` | solution | Ordner überwachen: Trigger `file`, verarbeiten, nach `done/` bzw. `error/` verschieben | v0.1.0-alpha.23 |
| `api-to-excel` | solution | API → Excel (`http.request` mit Paginierung → `excel.output`) | v0.1.0-alpha.23 |
| `database-to-csv` | solution | Datenbank → CSV mit `path: "out/{name}/{{ transform.id }}.csv"` (S78/S79) | v0.1.0-alpha.23 |
| `mail-attachment` | solution | E-Mail mit Anhang (`mail.send`) | v0.1.0-alpha.23 |
| `error-handling` | solution | Fehler-Link und Fehler-Workflow (`settings.onError`) | v0.1.0-alpha.23 |
| `webhook-github` | solution | Kochbuch: Webhook von GitHub (HMAC) | v0.1.0-alpha.23 |
| `webhook-shopify` | solution | Kochbuch: Webhook von Shopify (HMAC, base64) | v0.1.0-alpha.23 |
| `webhook-slack` | solution | Kochbuch: Events einer Slack-App (HMAC mit Zeitstempel) | v0.1.0-alpha.23 |
| `webhook-stripe` | solution | Kochbuch: Webhook von Stripe (HMAC mit Zeitstempel) | v0.1.0-alpha.23 |
| `open-meteo` | solution | Kochbuch: Wetter von Open-Meteo, ohne Anmeldung | v0.1.0-alpha.23 |
| `teams` | solution | Kochbuch: Nachricht an einen Teams-Kanal | v0.1.0-alpha.23 |
| `github` | solution | Kochbuch: Issues eines GitHub-Repositorys lesen und anlegen | v0.1.0-alpha.23 |
| `hubspot` | solution | Kochbuch: Kontakte in HubSpot | v0.1.0-alpha.23 |
| `lexware` | solution | Kochbuch: Kontakte in Lexware Office | v0.1.0-alpha.23 |
| `sharepoint` | solution | Kochbuch: ZIP-Dateien aus SharePoint (Microsoft Graph, OAuth2) | v0.1.0-alpha.23 |
| `csv-to-database-tested` | solution | CSV → Datenbank wie `csv-to-database`, mit Tests (`runnel test`) | v1.1.0 |
| `sharepoint-list` | solution | Liste aus SharePoint → Excel (`http.request` mit `m365`), mit Test | v1.1.0 |

Nicht übernommen sind die Kochbuch-Rezepte, die Beispieldaten mitbringen (`excel`, `xml`: `.xlsx`/`.xml` sind im
Katalog nicht erlaubt) oder ein Plugin brauchen (`iban`, `ldap`, `testdaten`): `runnel validate` kennt ihre Bausteine
ohne das Plugin nicht, und ADR 0030 lässt nur zugesagte Bausteine zu.

## Aufbau

```
index.json                          # Liste der Vorlagen mit Größe und SHA-256 je Datei (erzeugt)
<id>/
  template.yaml                     # Metadaten, Dateien, Variablen
  recipe.md                         # Rezept (englisch)
  files/
    {name}/{name}.workflow.yaml     # Inhalt der Dateien, Pfade relativ zum Projekt
    …
cmd/templates/, internal/catalog/   # Werkzeug: index.json erzeugen, Regeln prüfen, runnel validate
.github/                            # CI, Skript zum Laden eines Runnel-Releases, PR-Vorlage
```

Jeder Ordner auf oberster Ebene außer `bin` (Runnel für die Prüfung, nicht eingecheckt), `cmd`, `internal` und
versteckten Ordnern ist eine Vorlage.

### template.yaml

```yaml
id: csv-to-database              # = Name des Ordners; Kleinbuchstaben, Ziffern, einzelne Bindestriche, ≤ 40 Zeichen
name: CSV to database            # englisch, eine Zeile, ≤ 60 Zeichen
description: Reads a CSV file, … # englisch, ein Satz, ≤ 300 Zeichen
kind: solution                   # workflow | pipeline (genau eine Datei dieser Art) | solution (zwei oder mehr)
minVersion: v0.1.0-alpha.23      # kleinste Runnel-Version, die alle Bausteine, Felder und Ausdrücke kennt
files:                           # Pfade relativ zum Projekt; der Inhalt liegt unter files/<path>
  - path: "{name}/{name}.connection.yaml"   # in Anführungszeichen, weil der Wert mit { beginnt
  - path: "{name}/{name}.workflow.yaml"
  - path: "{name}/{name}.pipeline.yaml"
variables:                       # Variablen für project.yaml; fehlende legt der Editor an, vorhandene bleiben
  - name: OPEN_METEO_URL         # GROSSBUCHSTABEN, Ziffern, _
    description: Base address of the Open-Meteo API
    default: https://api.open-meteo.com/v1/
```

Unbekannte Felder sind ein Fehler. Neue Felder kommen nur additiv dazu (ADR 0029).

### Platzhalter `{name}`

Beim Anlegen wählt der Benutzer einen Namen; er ersetzt `{name}` in den Pfaden und im Inhalt aller Dateien, damit eine
Vorlage mehrmals angelegt werden kann. Regeln:

- Jeder Pfad enthält `{name}`. Verweise zwischen den Dateien einer Lösung nutzen ihn ebenfalls
  (`workflow: "{name}"`, `pipeline: "{name}"`, `onError: "{name}-on-error"`, `connection: "{name}"`,
  `path: /hooks/{name}`). Runnel verweist über Namen, nie über Pfade.
- Ersetzt wird `{name}` nur, wenn es nicht an eine weitere Klammer grenzt; `{{name}}` bleibt ein Ausdruck. Die Prüfung
  meldet solche Stellen, Ausdrücke schreibt man mit Leerzeichen: `{{ name }}`.
- Ein Wert, der mit `{name}` beginnt, steht in Anführungszeichen (`workflow: "{name}"`, `- path: "{name}/…"`), sonst liest YAML ein Objekt.
- Erlaubte Namen: Kleinbuchstaben, Ziffern und einzelne Bindestriche, mit einem Buchstaben am Anfang, höchstens 40
  Zeichen (z. B. `orders`, `import-2`). So bleibt der Name in Pfaden, YAML und IDs gültig.
- In `recipe.md` steht `{name}` für den gewählten Namen; der Editor kann ihn beim Anzeigen ersetzen.

### index.json

Wird mit `go run ./cmd/templates index` aus den Ordnern erzeugt und eingecheckt; nie von Hand ändern.

```json
{
  "format": 1,
  "templates": [
    {
      "id": "csv-to-database",
      "name": "CSV to database",
      "description": "Reads a CSV file, …",
      "kind": "solution",
      "minVersion": "v0.1.0-alpha.23",
      "files": [
        { "path": "template.yaml", "size": 312, "sha256": "…" },
        { "path": "recipe.md", "size": 4711, "sha256": "…" },
        { "path": "files/{name}/{name}.workflow.yaml", "size": 1234, "sha256": "…" }
      ]
    }
  ]
}
```

- `files` nennt **alle** Dateien des Ordners, auch `template.yaml` und `recipe.md`, mit Pfad relativ zum Ordner der
  Vorlage. Die Adresse einer Datei ist `<Katalog>/<id>/<path>`, z. B.
  `https://raw.githubusercontent.com/runnelhq/templates/v1/csv-to-database/files/%7Bname%7D/%7Bname%7D.workflow.yaml`
  (`{` und `}` prozentkodiert).
- Vorlagen sind nach `id` sortiert, Dateien in der Reihenfolge `template.yaml`, `recipe.md`, dann `files/…` nach Pfad.
  Gleiche Ordner ergeben byte-gleiches `index.json` (zwei Leerzeichen Einrückung, Zeilenende LF).
- `format` ändert sich nur, wenn ein Leser des alten Formats die Datei falsch verstehen würde. Neue Felder (z. B. eine
  Signatur, ADR 0030 „Später“) kommen additiv dazu.
- Alle Dateien sind mit LF eingecheckt (`.gitattributes`), auch unter Windows; die Prüfsummen gelten für die Dateien,
  wie GitHub sie ausliefert.

## Regeln

Die CI prüft alle Regeln; dieselben Prüfungen laufen lokal (Abschnitt „Prüfen“).

- **Dateien:** nur `template.yaml`, `recipe.md` und `files/`; jede Datei unter `files/` ist in `template.yaml`
  aufgeführt und umgekehrt. UTF-8 ohne BOM, Zeilenende LF, Zeilenumbruch am Ende, keine Links.
- **Pfade:** relativ, mit `/`, ohne `..`, `.`, Laufwerk oder `:`, ohne versteckte Dateien; Buchstaben, Ziffern, `.`,
  `_`, `-` und `{name}`. Zwei Pfade dürfen sich nicht nur in Groß- und Kleinschreibung unterscheiden (Windows).
- **Endungen:** `.yaml`/`.yml`, `.md` und `.js` (nur unter `scripts/`).
- **Arten von Dateien** nach
  [ADR 0032](https://github.com/runnelhq/runnel/blob/main/docs/adr/0032-einheitliche-dateien-und-namen.md) von Runnel:
  Jede YAML-Datei ist ein Baustein `<name>.<art>.yaml`, die Endung passt zu `kind`: `Workflow` (`.workflow.yaml`),
  `Pipeline` (`.pipeline.yaml`), `Trigger` (`.trigger.yaml`), `Connection` (`.connection.yaml`), `Environment`
  (`.environment.yaml`), `Test` (`.test.yaml`, ab Runnel 1.1). Der Name ist der Dateiname ohne Endung
  (Kleinbuchstaben, Ziffern, `-`); das Feld `name` gibt es in Bausteinen nicht. Keine `project.yaml` und keine
  Plugins: Eine Vorlage kommt in ein bestehendes Projekt; was sie dort braucht, steht unter `variables`.
- **Ordner:** Eine Lösung (`kind: solution`) legt alle Dateien im Ordner `{name}/` an (Unterordner erlaubt), z. B.
  `{name}/{name}.workflow.yaml`, `{name}/{name}.trigger.yaml`. So liegt jede angelegte Lösung beisammen und lässt sich
  als Ganzes verschieben oder löschen; mehrere Lösungen stören sich nicht. Ausnahme sind Skripte, die Runnel nur aus
  `scripts/` lädt (ADR 0028): `scripts/{name}.js`. Den Ordner wählt die Vorlage; für Runnel ist er bedeutungslos
  (ADR 0032), Namen müssen trotzdem im ganzen Projekt eindeutig sein, daher steht `{name}` auch im Dateinamen.
  Daten (`data/`, `inbox/`, `out/`) bleiben in den üblichen Ordnern des Projekts. Eine Vorlage mit einer Datei
  (`kind: workflow`/`pipeline`) nutzt den Ordner, den `runnel init` vorschlägt, z. B. `workflows/{name}.workflow.yaml`.
- **Trigger** immer mit `enabled: false`.
- **Tests** (`runnel test`, ADR 0033 von Runnel) ersetzen alles, was nach außen wirkt, durch Testdaten und Mocks:
  `allowExternal` ist nicht erlaubt. So läuft ein Test ohne Secrets, Netz und Datenbank, beim Anwender wie in der CI.
- **Secrets:** Felder für Zugangsdaten (`password`, `secret`, `token`, `apiKey`, `clientSecret`, `passphrase`,
  `privateKey` und alle Felder, die der Connection-Typ als Secret kennzeichnet) enthalten nur `${secret:NAME}`, nie
  einen Wert, auch nicht `${env:…}`.
- **Grenzen:** höchstens 50 Dateien und 4 MiB je Vorlage (`template.yaml` und `recipe.md` mitgezählt), 1 MiB je Datei,
  200 Vorlagen und 256 KiB für `index.json` – wie die Grenzen, mit denen Runnel den Katalog lädt.
- **Bausteine:** nur eingebaute Bausteine und Felder, die ADR 0029 zusagt; keine Plugins. Jede Vorlage besteht
  `runnel validate --strict` mit der Version aus `minVersion` (vor ihrem Erscheinen mit ihrem neuesten Release
  Candidate) und mit dem neuesten Release, und zwar zweimal in dasselbe Projekt angelegt (Namen `first` und
  `second-one`): So fallen gleiche Pfade von HTTP-Triggern oder Namen von Connections auf. Hat eine Vorlage Tests, müssen sie danach mit `runnel test` bestehen.
- **Sprache:** Namen, Beschreibungen, Rezepte, Kommentare und Texte in den Dateien **englisch** (ADR 0015); es gibt
  keine deutsche Fassung der Rezepte. README, PR-Beschreibungen und Commit-Nachrichten deutsch.

### recipe.md

Das Rezept erklärt die Vorlage im Editor und im Kochbuch der Website. Aufbau:

````markdown
# <name aus template.yaml>

<Wofür: ein bis drei Absätze, Links auf die Doku des Anbieters>

## What it creates
<Je Datei ein Punkt mit Erklärung, dann jede YAML- und JS-Datei vollständig:>
```yaml file={name}/{name}.workflow.yaml
<Inhalt, genau wie files/{name}/{name}.workflow.yaml>
```

## Setup
<Was danach einzustellen ist: Tabelle Name | Kind | Meaning für Secrets und Variablen, Connection, Trigger einschalten>

## Try it
<Wie man es ausprobiert: Befehle, Beispieldaten als ```text, erwartetes Ergebnis>

## Adapt it
<optional: Varianten, Grenzen, Hinweise>
````

- Titel und die Abschnitte `## What it creates`, `## Setup` und `## Try it` sind Pflicht, in dieser Reihenfolge;
  weitere Abschnitte sind erlaubt.
- Jede `.yaml`-, `.yml`- und `.js`-Datei der Vorlage steht genau einmal als Block mit `file=<path>` im Rezept, Byte für
  Byte wie unter `files/`. Ein Block mit `yaml`, `yml` oder `js` ohne `file=` ist ein Fehler – so gibt es im Rezept kein
  YAML, das nicht geprüft ist. Beispieldaten und Befehle stehen in Blöcken wie `text`, `powershell` oder `bash`.
- Secrets setzt man im Editor (Problems-Tab, Formular der Connection) oder mit `runnel secret set NAME`; das Rezept
  nennt beides und setzt keinen bestimmten Secret-Store voraus.

### minVersion bestimmen

`minVersion` ist die erste Version von Runnel, die alle verwendeten Bausteine, Felder **und ihre Bedeutung** kennt.

1. `templates probe` zeigt, ab welcher Version `runnel validate` die Vorlage annimmt – eine **untere Grenze**:
   ```bash
   for v in v0.1.0-alpha.17 v0.1.0-alpha.23; do .github/scripts/get-runnel.sh $v bin; done
   go run ./cmd/templates probe --runnel bin/runnel-v0.1.0-alpha.17 --runnel bin/runnel-v0.1.0-alpha.23
   ```
2. Im [CHANGELOG](https://github.com/runnelhq/runnel/blob/main/CHANGELOG.md) von Runnel prüfen, ab wann sich Felder
   und Ausdrücke so verhalten, wie die Vorlage es braucht. Beispiel: `csv.output` wertet `{{ transform.id }}` im `path`
   erst ab alpha.17 aus (S79); ältere Versionen nehmen `database-to-csv` an, legen aber eine Datei mit dem Namen
   `{{ transform.id }}.csv` an.
   Seit ADR 0032 (Dateien `<name>.<art>.yaml`, Verweise über Namen, alpha.23) gilt für alle Vorlagen mindestens
   `minVersion: v0.1.0-alpha.23`; ältere Versionen erkennen die Dateien nicht.
3. Gibt es den nötigen Baustein erst auf `main` von Runnel, wartet die Vorlage auf das nächste Release.
4. `minVersion` ist immer eine Release-Version (z. B. `v1.1.0`), nie ein Release Candidate. **Ein Release Candidate
   zählt als sein Release:** Nach `v1.1.0-rc.1` kommen nur noch Korrekturen, keine neuen Funktionen. Die Prüfung
   (`validate`, auch `--exact`) behandelt `v1.1.0-rc.2` deshalb wie `v1.1.0`, und solange `v1.1.0` noch nicht
   erschienen ist, prüft die CI eine Vorlage mit `minVersion: v1.1.0` mit dem neuesten Release Candidate
   (`.github/scripts/release-for.sh`). So lassen sich Vorlagen für ein neues Release vorbereiten und zum Release
   fertig mergen. Alpha- und Beta-Versionen zählen nicht als ihr Release.

## Prüfen

Voraussetzung: Go (Version aus `go.mod`). Vor jedem Push:

```bash
go test ./...
go run ./cmd/templates check
```

```bash
.github/scripts/get-runnel.sh v0.1.0-alpha.23 bin
go run ./cmd/templates validate --runnel bin/runnel-v0.1.0-alpha.23
```

| Befehl | Zweck |
|---|---|
| `go run ./cmd/templates index` | `index.json` aus den Ordnern erzeugen (verweigert bei Fehlern) |
| `go run ./cmd/templates check` | alle Regeln, Rezepte und Aktualität von `index.json` |
| `go run ./cmd/templates versions` | die `minVersion`s aller Vorlagen, eine je Zeile |
| `go run ./cmd/templates validate --runnel BIN [--exact]` | `runnel validate --strict` und, wenn es Tests gibt, `runnel test` für jede Vorlage, die BIN anbieten würde (mit `--exact` nur die mit genau seiner Version) |
| `go run ./cmd/templates probe --runnel BIN…` | erste Version, ab der `validate` jede Vorlage annimmt |
| `go run ./cmd/templates render ID DIR --name NAME` | Vorlage in ein Projekt anlegen, zum Ausprobieren; nennt die Variablen für `project.yaml` |
| `.github/scripts/get-runnel.sh VERSION DIR` | Linux-Build eines Releases laden, gegen `SHA256SUMS` prüfen, als `DIR/runnel-VERSION` ablegen |

Exit-Codes des Werkzeugs: 0 in Ordnung, 1 Fehler gefunden, 2 falsche Argumente. Meldungen im Format
`datei[:zeile]: error: text`. Unter Windows Runnel von der Release-Seite laden und mit `--runnel` angeben.

Die CI (`.github/workflows/ci.yml`) führt Tests und `check` unter Linux und Windows aus, `golangci-lint` v2.15.0 und
`validate` mit jeder `minVersion` sowie mit dem neuesten Release; wöchentlich läuft sie erneut, damit ein neues Release
von Runnel, das eine Vorlage nicht mehr annimmt, auffällt.

## Beiträge

- **Kleine PRs**, eine Art je PR: eine Vorlage (`Vorlage: …`), Werkzeug, CI (`CI: …`) oder Qualität (`Q-Doku: …`).
  Titel und Commit-Nachrichten deutsch im Format `<Art>: <Inhalt>`. Die PR-Vorlage fragt nach `minVersion`,
  Sicherheit und Prüfung.
- **Neue Vorlage:** Ordner `<id>/` mit `template.yaml`, `recipe.md` und `files/` anlegen, `index` ausführen, mit
  `render` in ein Testprojekt anlegen und wirklich ausprobieren (`runnel run`, bei Triggern `runnel serve`), dann
  `check` und `validate`. Die Tabelle „Vorlagen“ oben ergänzen.
- **Inhalt:** eine Vorlage löst eine übliche Aufgabe vollständig, läuft nach dem Setup ohne weitere Änderung und zeigt
  im Rezept, wie man sie ohne Risiko ausprobiert (Beispieldaten als Text, lokale Testserver, ausgeschaltete Trigger).
  Programme (`shell.*`) und Skripte (`core.script`) nur, wenn die Aufgabe sie braucht; das Rezept sagt, was sie tun.
- **Werkzeug:** Go ohne neue Abhängigkeiten; einzige Abhängigkeit ist `github.com/goccy/go-yaml` (MIT), dieselbe wie
  in Runnel. Neue Abhängigkeiten nur mit Begründung, MIT-kompatibler Lizenz und fester Version.
- Geänderte Vorlagen behalten ihre `id`; eine `id` wird nie für etwas anderes wiederverwendet.

## Tag v1

Runnel 1.x liest den Katalog unter `https://raw.githubusercontent.com/runnelhq/templates/v1/` (ADR 0030 Abschnitt 2).
`main` ist der Arbeitsstand; der Tag `v1` ist der veröffentlichte Stand und wandert mit, wenn neue oder verbesserte
Vorlagen fertig sind – ohne neues Release von Runnel.

1. Alle PRs für den Stand sind auf `main` gemergt; die CI auf `main` ist grün (auch `validate` mit dem neuesten
   Release).
2. Der Maintainer setzt den Tag auf diesen Commit von `main`:
   ```bash
   git fetch origin main
   git tag -f -a v1 -m "Katalog v1: <Kurzbeschreibung>" origin/main
   git push -f origin v1
   ```
3. Prüfen, dass `https://raw.githubusercontent.com/runnelhq/templates/v1/index.json` den neuen Stand zeigt (GitHub
   speichert Rohdateien einige Minuten zwischen; Runnel prüft höchstens einmal am Tag mit `ETag`).

Regeln für den Tag:

- Nur Commits von `main` mit grüner CI; nie einen Stand, den `runnel validate` mit dem neuesten Release ablehnt.
- Eine Vorlage, die Runnel 1.x schon anbietet, bleibt unter derselben `id` erhalten; ändert sie sich so, dass Anwender
  sie anders einstellen müssen, bekommt sie eine neue `id`.
- `minVersion` darf steigen (die Vorlage verschwindet dann für ältere Versionen), Felder in `index.json` und
  `template.yaml` kommen nur additiv dazu.
- Für Runnel 2.x entsteht ein Tag `v2`; `v1` wird dann von einem Zweig `release/v1` aus weitergeführt.

## Lizenz

[MIT](LICENSE), wie Runnel. Vorlagen und Rezepte dürfen frei in eigene Projekte übernommen werden.
