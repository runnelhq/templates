<!--
Titel deutsch im Format „<Art>: <Inhalt>“, z. B. „Vorlage: CSV in eine Datenbank“, „CI: …“, „Q-Doku: …“.
Regeln: README.md. Nicht zutreffende Abschnitte mit „Keine“ bzw. „Entfällt“ beantworten, nicht löschen.
-->

## Art
<!-- genau eine: Vorlage (neu oder geändert), Werkzeug, CI, Qualität (Doku, Regeln) -->

## Inhalt
<!-- Was ändert sich und warum; bei Vorlagen: id, kind, angelegte Dateien, Variablen und Secrets -->

## minVersion
<!-- Gewählte minVersion und Begründung: Ergebnis von „templates probe“ und die Einträge im CHANGELOG von Runnel
     zu Bausteinen, Feldern und Ausdrücken, die die Vorlage nutzt; sonst „Entfällt“ -->

## Prüfen
<!-- go test ./..., go run ./cmd/templates check, validate mit minVersion; wie man die Vorlage ausprobiert hat -->

## Sicherheit
<!-- Programme (shell.*), Skripte (core.script), Netzwerkzugriffe, Secrets der Vorlage; sonst „Keine“ -->

## Abhängigkeiten
<!-- Neue Abhängigkeiten mit Begründung, Lizenz (MIT-kompatibel) und fester Version; sonst „Keine neuen“ -->
