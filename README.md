# Requests

Members of the fictional South Bay Sailing Club can submit maintenance, administrative and general enquiries, follow their conversation, add comments and confirm resolution. Administrators can assign maintenance requests, set a priority and category, keep private notes and review unresolved requests on screen. The club history contains fictional closed examples.

## Start with a club rule

[Follow a clubroom enquiry](docs/DEMO.md) from the member’s first question to the committee’s reply and the member’s decision to close it. The guide includes a prompt for adapting the app and links to the code behind each step.

The [original brief](https://journal.backbar.run/apps/requests/#brief) and [early build record](https://journal.backbar.run/builds/requests-round-3/) show how the project started. This development checkout has moved on since that build.

## Development status

Each installation uses one SQLite database. For a campus moving from the pilot, follow [the database instructions](docs/DEMO.md#start-with-the-shared-club-database) and keep its original files separate for rollback.

Use fictional details only. The local walkthrough uses simulated roles and temporary records. The app uses Melbourne time by default. Keep external email, captured delivery and noticeboard events off. The gateway handles sign-in and codes. For South Bay, turn the word filter on. The server schedules the [reset of shared examples](docs/DEMO.md#resetting-the-public-south-bay-example).

Requests uses Circuit to limit volunteer access to assigned requests. Check [go.mod](go.mod) for the version this checkout uses. The [CI](.github/workflows/ci.yml) and [mutation](.github/workflows/mutation.yml) workflows pin the corresponding release commit. The [adoption record](design-docs/assigned-record-adoption.md) distinguishes the development candidate from the original adoption.

Deployment still depends on completing acceptance and confirming the provisional decisions.

- [Workflow and decisions](design-docs/_index.md)
- [Requests access matrix](design-docs/access-matrix.md)
- [Privacy and retention](design-docs/privacy.md)
- [Owner wording review](STRINGS.md)
- [Pilot build report and validation](BUILD-REPORT.md)
