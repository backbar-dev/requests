# Recipes

These examples use Gas at the same Circuit version as Requests. Apply them
to [the declaration](../backbar.yaml), [the handlers](../internal/web/server.go)
and [the access matrix](../design-docs/access-matrix.md) for this app.
Follow [the project rules](../AGENTS.md) before changing access or storage.

The starter's notes example applies to a fresh Gas app. Requests keeps
[existing records separate](../internal/store/starter_migration_test.go).
The host file example uses a demonstration volume. A server operator
decides the mounts for each copy.

After a change run `make test`, `make lint` and `make generate`. Check the
generated files and run `make ci` before pushing.

## [A page for signed-in people](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#a-page-for-signed-in-people)

## [A page for one role](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#a-page-for-one-role)

## [Pages under one path share one access level](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#pages-under-one-path-share-one-access-level)

## [A change to the database](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#a-change-to-the-database)

## [Removing the starter's notes](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#removing-the-starters-notes)

## [Records that belong to one person](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#records-that-belong-to-one-person)

## [Records shared one at a time](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#records-shared-one-at-a-time)

## [Submissions from people who are not signed in](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#submissions-from-people-who-are-not-signed-in)

## [Records that belong to another record](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#records-that-belong-to-another-record)

## [A list that everyone reads and administrators keep](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#a-list-that-everyone-reads-and-administrators-keep)

## [Records added for someone else](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#records-added-for-someone-else)

## [Dates, times and time zones](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#dates-times-and-time-zones)

## [Bookings that must not overlap](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#bookings-that-must-not-overlap)

## [Tests outside the access matrix](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#tests-outside-the-access-matrix)

## [Reading files the host produces](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#reading-files-the-host-produces)

## [Calling an outside service](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#calling-an-outside-service)

## [Sending email](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#sending-email)

## [Emailing the members of a group](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#emailing-the-members-of-a-group)

## [Receiving a webhook](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#receiving-a-webhook)

## [Something that runs on a schedule](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#something-that-runs-on-a-schedule)

## [Work outside the request](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#work-outside-the-request)

## [Who is signed in](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#who-is-signed-in)

## [Email through the job queue](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#email-through-the-job-queue)

## [Shown inside the Front desk](https://github.com/backbar-dev/gas/blob/d8b0093fe958429e8bf4699ee2a2538b3959a56a/docs/RECIPES.md#shown-inside-the-front-desk)
