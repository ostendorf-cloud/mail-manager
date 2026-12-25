---
title: mail-manager
description: Dein Postfach als eine Seite pro Tag, mit Zusammenfassungen und Vorschlägen, die auf deinen Klick warten.
icon: lucide:house
---

mail-manager liest deine Postfächer per IMAP und zeigt jeden Tag sortiert: was dich braucht, was gut zu wissen ist, was Werbung ist und was Programme geschickt haben. Ein Modell fasst jede Mail kurz zusammen und darf eine Aktion vorschlagen. Auf Wunsch schlägt es eine Antwort vor, die du bearbeitest und als Entwurf in deinem Postfach speicherst. Mail ändert sich erst nach deinem Klick oder durch eine Regel, die du eingeschaltet hast.

- [mail-manager starten](/getting-started/run-mail-manager), auf deinem Rechner mit Compose.
- [Mit Helm installieren](/getting-started/install-with-helm), in einem Kubernetes-Cluster.
- [Postfach verbinden](/guides/connect-a-mailbox) und [Modell wählen](/guides/choose-a-model), dann [auf eine Mail antworten](/guides/reply-to-a-mail).
- [Postfach aufräumen](/guides/clean-up-a-mailbox), wenn es voll von alter Mail und Newslettern ist.
- [Mail mit Regeln sortieren](/guides/sort-mail-with-rules). Eine Regel schlägt vor oder handelt selbst, wenn du sie einschaltest, und mail-manager schlägt aus deinen Entscheidungen Regeln vor.
- [Über eine Mail benachrichtigt werden](/guides/get-notified-about-a-mail) per Web Push, wenn eine Regel sie auswählt.
- [Wie ein Tag entsteht](/concepts/how-a-day-is-made) und [was gespeichert wird](/concepts/what-is-stored).
- [Einstellungen](/reference/settings), [Befehle](/reference/commands) und [Betrieb](/operations/database-roles).
- [API-Referenz](/api).

## Grenzen

- Es ist kein Mailprogramm. Du kannst nicht verschicken, suchen oder Ordner durchsehen. Die einzige Mail, die du schreiben kannst, ist ein Entwurf für eine Antwort.
- Es verschickt nie eine Mail. Gelöscht wird nur, wenn du ein Aufräumen bestätigst, und dann wandern die Mails in den Papierkorb deines Postfachs.
- Was aus einer Mail abgeleitet wurde, bleibt 90 Tage. Ältere Tage sind leer.
