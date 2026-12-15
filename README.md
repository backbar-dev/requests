# Requests

Members of the fictional South Bay Sailing Club can submit maintenance, administrative and general enquiries, follow their conversation, add comments and confirm resolution. Administrators can assign maintenance requests, set a priority and category, keep private notes and review unresolved requests on screen. The club history contains fictional closed examples.

## Start with a club rule

[Follow a clubroom enquiry](docs/DEMO.md) from the member’s first question to the committee’s reply and the member’s decision to close it. The guide includes a prompt for adapting the app and links to the code behind each step.

The [original brief](https://journal.backbar.run/apps/requests/#brief) and [early build record](https://journal.backbar.run/builds/requests-round-3/) show how the project started. This development checkout has moved on since that build.

## Development status

The current checkout still contains the pilot’s workspace storage. The supported replacement will use one SQLite database per installation. Do not enable the retired team settings or create a workspace to run this candidate. Full sign-in and database testing await the matching Interlock and Circuit releases.

Use fictional details only. The local walkthrough uses simulated roles and temporary records. The app uses Melbourne time by default. Keep external email, captured delivery and noticeboard events off. The gateway handles sign-in and codes. The demo server owns the optional word filter and the planned reset of shared examples.

Requests uses Circuit to limit volunteer access to assigned requests. Check [go.mod](go.mod) for the version this checkout uses. The [CI](.github/workflows/ci.yml) and [mutation](.github/workflows/mutation.yml) workflows pin the corresponding release commit. The [adoption record](design-docs/assigned-record-adoption.md) distinguishes the development candidate from the original adoption.

Deployment still depends on completing acceptance and confirming the provisional decisions.

- [Workflow and decisions](design-docs/_index.md)
- [Requests access matrix](design-docs/access-matrix.md)
- [Privacy and retention](design-docs/privacy.md)
- [Owner wording review](STRINGS.md)
- [Pilot build report and validation](BUILD-REPORT.md)
