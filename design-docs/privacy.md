---
title: Privacy
summary: How Requests handles demonstration identities and club records.
status: in development
contact: Pilot coordinator
decided-by: Pilot coordinator
weight: 20
---

# Privacy

Requests is a demonstration for the fictional South Bay Sailing Club. Use invented details and keep personal and sensitive information out of free text.

## Information and access

The app stores the verified synthetic identity's name and email address, the request title and description, the chosen resource and category, comments, assignment, priority, status history and internal notes. The member sees their own requests. The volunteer can work on their assigned maintenance requests. An administrator can access club requests and their internal notes.

Administrators can view the club’s unresolved requests. CSV downloads are unavailable. Request titles appear on screen, so use only invented details.

## Storage and retention

Requests uses one SQLite database per installation. Visitors to the shared demo use the same club records. The club history examples are fictional. The demo operator must configure and verify the scheduled reset before opening the demo to visitors.

On an explicit account switch from a conversation, the public demo may leave its request ID, demo generation, account type and time in this tab’s session storage. It consumes the marker on the next eligible page. It can act only within five minutes, on the same dataset, after the account changes, and by following a link rendered in the new account’s inbox. A failed switch may leave an unused marker until the next visit or the tab closes. The marker contains no draft, request text, name or URL. The gateway still returns to the fixed inbox.

Any copies downloaded from an earlier version remain with the person who saved them. Backup copies follow the server's retention policy.

## Deliveries

South Bay keeps status email and external delivery off. The public demonstration Club mail list shows a fixed notice in the member inbox when the club resolves a request. The notice opens that request and includes only the category, request reference and time. It carries no request text, identity, replies or internal notes. The two optional Front desk event keys remain declared but inactive. Leave both event settings unset. A future private demo inbox is outside this increment.
