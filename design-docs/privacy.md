---
title: Privacy
summary: How Requests handles demonstration identities and workspace records.
status: in development
contact: Pilot coordinator
decided-by: Pilot coordinator
weight: 20
---

# Privacy

Requests is a demonstration for the fictional South Bay Sailing Club. Use invented details and keep personal and sensitive information out of free text.

## Information and access

The app stores the verified synthetic identity's name and email address, the request title and description, the chosen resource and category, comments, assignment, priority, status history and internal notes. The member sees their own requests. The volunteer can work on their assigned maintenance requests. An administrator can access requests in the same workspace and their internal notes. No application role grants access to a different workspace.

The unresolved CSV contains request title, category, priority, status and update time. It is scoped to the signed-in administrator's workspace and excludes email addresses, conversation text and internal notes.

## Storage and retention

Circuit selects the workspace file from the sign-in service's verified team claim. The app holds no copy of one workspace's records in another workspace. Fixtures in club history are synthetic and fixed with the release. The demonstration coordinator is responsible for eviction, mailbox cleanup and the retention cap. Circuit handles the app's usage, expiry and tombstone operations.

The demonstration keeps request records while the workspace is retained. An exported CSV is a copy held by the administrator who downloaded it. Backup copies follow the server's retention policy. The coordinator must reapply tombstones before serving restored data.

## Deliveries

The planned status email sends one message to the original requester's verified address through the demonstration capture transport. The pilot has mail disabled pending file-aware queue and capture declaration support. The proposed template uses a status label and request link. The noticeboard contract sends the event key, workspace, minute and optional fixed resource key. It does not include request text or names.
