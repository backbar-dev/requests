---
title: Requests
summary: Members send and follow enquiries, and the club coordinates the work in its workspace inbox.
status: in development
contact: Pilot coordinator
decided-by: Pilot coordinator
weight: 50
---

Members can report maintenance issues, send an administrative or general enquiry, comment on the conversation, and confirm resolution. The administrator allocates maintenance work, controls priority and category, and reviews unresolved requests. Each workspace has its own SQLite file. The club's archived examples are fixed synthetic release data.

## Who does what

| Role | Held by | Does in the app |
|---|---|---|
| Member | Alex Morgan and the other signed-in personas | Sends requests, follows the member's own requests, and confirms resolution |
| Volunteer | Jamie Chen | Works on assigned maintenance requests |
| Administrator | Taylor Reid | Reviews the workspace inbox, triages work, adds internal notes and exports unresolved items |

## Decisions

1. provisional: requests require sign-in. The landing page, privacy information and access policy are readable before sign-in.
2. The organisation's network opens no signed-in page. The demonstration access contract gives the network no record permissions.
3. The sign-in service assigns the app roles to the three demonstration personas.
4. provisional: members see their own requests, volunteers see assigned maintenance requests and administrators see the workspace inbox. Only the sender confirms resolution.
5. provisional: HARD: personal. Requests stores signed-in synthetic names and addresses and rejects sensitive information as a use of the demonstration.
6. provisional: HARD: only the designated capture inbox receives fixed status mail, the Front desk receives declared event keys, and administrators can download the explicitly required scoped CSV. The app has no other outbound access.
7. No card opens signed-in pages in the demonstration.

destroys-data: 0002_drop_notes.sql: the starter's demo notes, which this app never used

## Workflow

provisional: a request starts Submitted, proceeds to In progress, reaches Resolved, then closes when its sender confirms. The administrator can return a resolved request to In progress when work resumes. Submitted and In progress are the statuses in the unresolved report. The report excludes messages, email addresses, internal notes and assignment details.

provisional: triage accepts a volunteer's club address as the assignment destination. Only the club sign-in service can issue the volunteer role. A maintenance request may have one current assignment. Assigning a request does not change its status.

provisional: the CSV includes the title, category, priority, status and club-local update time. Values that spreadsheet applications could treat as formulas are escaped.

provisional: a volunteer can send requests and confirm their own, but the assigned-only volunteer list omits an unassigned request they sent. The demonstration brief has not specified how a volunteer finds such a confirmation. No second personal inbox is implied.

## Connections

The [connections](connections.md) page lists the app's declared services. The [privacy notice](privacy.md) describes workspace retention and the contents of the CSV and captured messages.
