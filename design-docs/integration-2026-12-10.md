---
title: Assigned Requests integration trial
summary: The December 10 trial covered assigned volunteer access, sender confirmation and migration compatibility on the pre-release Circuit build.
---

# Assigned Requests integration candidate

This undeployed candidate uses Circuit source `b00d5438dcad37866f1da56791bf5068e4f94536`
through `v0.29.3-0.20261210012206-b00d5438dcad`. This is an unreleased
pseudo-version, not a Circuit release. Circuit's promised v0.30.0 removal
of deprecated team aliases and the compatible app upgrade remain separate
release work. No publish or deployment is implied.

The existing access matrix is unchanged. Circuit now evaluates the current
assignee on the root request. An assigned volunteer can list and read that
maintenance request, comment and progress it. Reassignment and removal
withdraw that access; the sender-only confirmation rule remains separate.
A sender who now holds the volunteer role can confirm a resolved request
without receiving its conversation. The outcome redirects to the existing
submission page, which shows the confirmation. Discovery of an unassigned
volunteer's own confirmation remains the unresolved product decision already
recorded in the index.

The additive team migration backfills the root assignment from the original
pilot table without removing rows. Writes maintain the old assignment table
in the same transaction. Its insert, update and delete triggers also keep the
new root column current when an older pilot writes during rollback or overlap.
The old table is a compatibility projection, not an independently owned record
resource: it has no current app read path or route, and all its current writes
are the request Edit operation above. Its obsolete managed-record declaration
is removed; the declared requests resource covers assignment authority.
Authorisation reads only the root column, through Circuit's context-bound
grant predicates. No current volunteer role is stored in app data.

Focused checks pass for the real signed-router assignment journey, cross-team
refusals, reassignment and removal, sender-only confirmation, original workflow,
migration preservation and older-writer updates. The official file-backed
matrix runs all 12 documented actions against the actual handler and team
stores. Generation and ordinary `go vet` are preflight checks, not full CI or
pilot acceptance. The frozen acceptance reports and expected inventories are
unchanged. Full suites still require the disposable validation box.

New volunteer inbox and confirmation wording is draft copy. All original
provisional decisions and hard deployment gates remain in force. Independent
security review and the remaining release, acceptance and discovery work are
required before this can be treated as ready for a demonstration deployment.

Independent review found two separate shared mutation-observer discrepancies:
`internal_notes` and `status_changes` report a switched team lookup as widened
while the actual matrix remains green. The shared runner already seeds their
child markers. Those results are retained as a blocker requiring investigation;
no access cell, fixture marker or mutation expectation is relaxed here.
