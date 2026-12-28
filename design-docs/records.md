---
title: Records
summary: Who can read and who can change each kind of record the app keeps.
---

This page is generated from the app's declaration (`app.yaml`) and its code. Do not edit it by hand.

| Records | Who can read them | Who can change them |
|---|---|---|
| Requests (`requests`) | Everyone with the Administrator role. Others with the Volunteer role see only records assigned to them. Other members see their own. | The same people who may read the record. A sender-only action applies to the person who submitted it. |
| Comments (`comments`) | Everyone who can read its request | Everyone who can change its request |
| Internal notes (`internal_notes`) | Everyone who holds the Administrator role, if they can also read its request | Everyone who holds the Administrator role, if they can also change its request |
| Status changes (`status_changes`) | Everyone who can read its request | Everyone who can change its request |

A break-glass card and a device on the organisation's network name nobody, so they never reach records kept for one person.

## Reading across everyone's records

The app's code reads every person's records in these places, for the reasons given.

| Records | Reason |
|---|---|
| Comments | The public South Bay demo uses reply references and times to show activity between its two fictional accounts without publishing comment text or names. |
| Requests | The public South Bay demo lists only request references, categories and times for fictional member enquiries. |
| Status changes | The public South Bay demo counts status changes against the conversation history limit so that reply links still open visible comments. |
