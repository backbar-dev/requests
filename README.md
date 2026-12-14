# Requests

Members of the fictional South Bay Sailing Club can submit maintenance, administrative and general enquiries, follow their conversation, add comments and confirm resolution. Administrators can assign maintenance requests, set a priority and category, keep private notes and review or export unresolved requests. The club history contains fictional closed examples.

Each demonstration workspace has a separate SQLite file. Requests needs a gateway that verifies and signs a team claim, with `GATEWAY_SENDS_TEAM=true` and `GATEWAY_ASSERTION=enforce`. The coordinator can inspect usage and expire a workspace on Circuit's private lifecycle listener. Set `KIT_TEAM_TOKEN` to enable that listener. The app uses Australia/Melbourne time by default.

Set `EVENTS_URL` and `EVENTS_TOKEN` together to enable best-effort noticeboard events after a change commits. Set `FRAME_ANCESTOR` and `BUILT_URL` for the Front desk presentation. The current pilot keeps captured status mail disabled and refuses configured SMTP or capture delivery on startup. It uses Circuit v0.30.1 to declare assigned-volunteer access on request records. This is a development candidate: the remaining acceptance work and provisional decisions still gate deployment. See [the assigned-record adoption record](design-docs/assigned-record-adoption.md).

- [Workflow and decisions](design-docs/_index.md)
- [Requests access matrix](design-docs/access-matrix.md)
- [Privacy and retention](design-docs/privacy.md)
- [Owner wording review](STRINGS.md)
- [Pilot build report and validation](BUILD-REPORT.md)
