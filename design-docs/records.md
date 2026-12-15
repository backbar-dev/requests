---
title: Records
summary: Who can read and who can change each kind of record the app keeps.
---

This page is generated from the app's manifest (`app.yaml`) and its code. Do not edit it by hand.

| Records | Who can read them | Who can change them |
|---|---|---|
| Legacy starter notes (shared database, rollback only, no Requests route) (`notes`) | Everyone who holds the Administrator role | Everyone who holds the Administrator role |
| Requests (`requests`) | Everyone with the Administrator role. Others with the Volunteer role see only records assigned to them. Other members see their own. | The same people who may read the record. A sender-only action applies to the person who submitted it. |
| Comments (`comments`) | Everyone who can read its request | Everyone who can change its request |
| Internal notes (`internal_notes`) | Everyone who holds the Administrator role, if they can also read its request | Everyone who holds the Administrator role, if they can also change its request |
| Status changes (`status_changes`) | Everyone who can read its request | Everyone who can change its request |

A break-glass card and a device on the organisation's network name nobody, so they never reach records kept for one person.

## Records kept apart for each workspace

Every kind of record above belongs to one workspace. Nobody reaches the records of another workspace, whatever role they hold, except where the app reads across everyone's records, as listed below.

## Reading across everyone's records

The app's code never reads across everyone's records.
