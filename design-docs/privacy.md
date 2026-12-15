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

Administrators can view unresolved requests in their workspace. CSV downloads are unavailable. Request titles appear on screen, so use only invented details.

## Storage and retention

Circuit selects the workspace file from the sign-in service's verified team claim. The app holds no copy of one workspace's records in another workspace. Fixtures in club history are synthetic and fixed with the release. The demonstration coordinator is responsible for eviction, mailbox cleanup and the retention cap. Circuit handles the app's usage, expiry and tombstone operations.

The demonstration keeps request records while the workspace is retained. Any copies downloaded from an earlier version remain with the person who saved them. Backup copies follow the server's retention policy. The coordinator must reapply tombstones before serving restored data.

## Deliveries

South Bay keeps status mail and external delivery off. The two optional Front desk event keys remain declared but inactive. Leave both event settings unset. A future private demo inbox is outside this increment.
