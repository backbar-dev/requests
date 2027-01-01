---
title: Requests
summary: Members send and follow enquiries, and the club coordinates the work in its club inbox.
status: in development
contact: Pilot coordinator
decided-by: Pilot coordinator
weight: 50
---

Members can report maintenance issues, send an administrative or general enquiry, comment on the conversation, and confirm resolution. The administrator allocates maintenance work, controls priority and category, and reviews unresolved requests. Each installation uses one SQLite file. The club's archived examples are fixed synthetic release data.

In Chartroom, a member can compare descriptions when several requests on the page have the same title. While descriptions are visible, Older requests keeps the comparison on. Hide descriptions returns to the same page without the excerpts. When a member starts a request on an older page, Cancel and the link after sending both return to that page. Latest requests opens the list with the newest activity first.

The conversation keeps an unsent comment and its form key together in the page. While the comment contains text, the browser can ask before leaving. Cancelling keeps the form intact. A successful send or clearing the field removes the warning. After submission the current history entry keeps the form key and whether the result needs checking until an inline success. If the response goes missing, reloading and resending the same comment uses that key again. The app never copies the comment text to browser storage.

## Who does what

| Role | Held by | Does in the app |
|---|---|---|
| Member | Alex Morgan and the other signed-in personas | Sends requests, follows the member's own requests, and confirms resolution |
| Volunteer | Jamie Chen | Works on assigned maintenance requests |
| Administrator | Taylor Reid | Reviews the club inbox, triages work, adds internal notes and reviews unresolved requests on screen |

## Decisions

1. provisional: requests require sign-in. The landing page, privacy information and access policy are readable before sign-in.
2. The organisation's network opens no signed-in page. The demonstration access contract gives the network no record permissions.
3. The sign-in service assigns the app roles to the three demonstration personas.
4. provisional: members see their own requests, volunteers see assigned maintenance requests and administrators see the club inbox. Only the sender confirms resolution.
5. South Bay demo only. The data class is personal because Requests stores names and email addresses. Use invented details only. Never enter real or sensitive information. The shared demo requires a scheduled reset before activation.
6. South Bay demo only. Only club administrators can view its unresolved report, on screen only. A member sees a fixed notice in Club mail when the club records a resolution. CSV download, status email, external delivery and optional Front desk events stay off. A future private demo inbox is separate.
7. No card opens signed-in pages in the demonstration.

The starter table has no reader or writer in Requests. Keep every migration already recorded. Before retiring the empty table, refuse to start on any starter file or any campus file with rows in `notes`. Keep the original file for rollback. The administrator’s `internal_notes` belong to requests and remain in place.

destroys-data: 0004_drop_notes.sql: the starter's demo notes, which this app never used

## Workflow

provisional: a request starts Submitted, proceeds to In progress, reaches Resolved, then closes when its sender confirms. The administrator can return a resolved request to In progress when work resumes. Submitted and In progress are the statuses in the unresolved report. Titles can contain identifying details. The Chartroom preview can also show the first listed request’s description. Use invented details only.

provisional: triage accepts a volunteer's club address as the assignment destination. Only the club sign-in service can issue the volunteer role. A maintenance request may have one current assignment. Assigning a request does not change its status.

The South Bay report shows Submitted and In progress requests for the club.

provisional: a volunteer can send requests and confirm their own, but the assigned-only volunteer list omits an unassigned request they sent. The demonstration brief has not specified how a volunteer finds such a confirmation. No second personal inbox is implied.

provisional: in the local demonstration a clubroom form goes directly to administration as a clubroom request. A community group can ask about a weekday for up to 60 people, with or without the galley. The South Bay clubhouse handbook supplies these rules. The enquiry does not establish availability. The optional arrival and departure times extend the period compared against other open enquiries on the page. The original event time stays in the title. The description records any extra room use.

## Connections

The [connections](connections.md) page lists the app's declared services. The [privacy notice](privacy.md) describes demo retention and the on-screen report and status messages. Club mail opens the original request only when the resolution time matches a visible entry in its history.

In the Chartroom demonstration, the unresolved report counts submissions and work in progress on the current page. It suggests the highest priority submitted request on that page, then the oldest by submission time. This leaves the report order and pagination unchanged. The administrator chooses whether to start work.

The administrator can check replies before starting work from the inbox or the unresolved report. A reopened request shows comments since the last resolution, including the follow-up that prompted the committee to reopen it. The conversation retains earlier work.

provisional: the member demonstration uses a loose boat shed latch because the starting records already contain the trolley fault. The shortcut follows the most recently updated matching maintenance request on the current page through resolution. It uses the existing form and never submits or combines records automatically.

provisional: for overlapping clubroom enquiries, the committee can suggest a later time on the same day. The example preserves the event length, setup and pack-up and checks other open enquiries on this page. Only an explicit comment submission records the proposal. It never changes the requested times or books the room.
