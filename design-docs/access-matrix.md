---
title: Requests access matrix
summary: Which signed-in roles can read and change requests and their records.
status: in development
contact: Pilot coordinator
decided-by: Pilot coordinator
weight: 30
---

# Requests access matrix

The access matrix covers the app's signed-in record routes. “Another team” means an administrator in a different workspace. The cells compare access to the workspace under test. People who sign in to a different workspace work inside that workspace alone.

| Action | Route | Owner | Another person | Administrator | Volunteer | Another team | Not signed in | Network | Break-glass card |
|---|---|---|---|---|---|---|---|---|---|
| List requests `request.list` | `GET /requests` | own | own | yes | assigned | no | no | no | no |
| Open a request and its conversation `request.read` | `GET /requests/{id}` | own | own | yes | assigned | no | no | no | no |
| Submit a request `request.create` | `POST /requests` | yes | yes | yes | yes | no | no | no | no |
| Add a comment `comment.create` | `POST /requests/{id}/comments` | own | own | yes | assigned | no | no | no | no |
| Confirm resolution `request.confirm` | `POST /requests/{id}/confirm` | own | own | own | own | no | no | no | no |
| Assign, prioritise or categorise `request.triage` | `POST /admin/requests/{id}/triage` | no | no | yes | no | no | no | no | no |
| Change the status `request.progress` | `POST /requests/{id}/progress` | no | no | yes | assigned | no | no | no | no |
| Open the administrator inbox `request.inbox` | `GET /admin` | no | no | yes | no | no | no | no | no |
| Read internal notes `note.read` | `GET /admin/requests/{id}/notes` | no | no | yes | no | no | no | no | no |
| Add an internal note `note.create` | `POST /admin/requests/{id}/notes` | no | no | yes | no | no | no | no | no |
| Read the unresolved report `request.report` | `GET /admin/report` | no | no | yes | no | no | no | no | no |
| Download the unresolved report `request.export` | `GET /admin/report.csv` | no | no | yes | no | no | no | no | no |

provisional: request.list and request.read use owner-only access for ordinary members and a workspace inbox for administrators. The approved volunteer column permits assigned maintenance requests.

provisional: request.create allows members to send requests under their own verified identity, including when they also hold a privileged role.

provisional: comment.create follows the request's participant rules. The assignment is specific to one maintenance request.

provisional: request.confirm is restricted to the sender of a resolved request. An administrator can confirm only a request they sent.

provisional: request.triage and request.inbox are for the workspace administrator. request.progress permits the workspace administrator and the currently assigned volunteer.

provisional: note.read and note.create are for workspace administrators. Internal notes are never part of the ordinary conversation.

provisional: request.report and request.export are separate administrator actions in the same workspace. The report covers Submitted and In progress requests.

provisional: the gateway refuses signed-in people with no app role. The demonstration does not admit network identities or cards to record routes.

## Pilot verification

Circuit v0.29.1 cannot execute the `assigned` cells, and its matrix runner does not examine records in separate workspace files. These cells describe the brief. They remain pending shared ownership and testkit support.
