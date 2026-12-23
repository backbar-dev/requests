---
title: Assigned-record adoption
summary: Source and verification evidence for Requests' adoption of Circuit's assigned-record rule.
---

# Assigned-record adoption

## Development candidate

The Requests candidate uses Circuit v0.32.0. The [module](../go.mod) names the release, [go.sum](../go.sum) records its checksum, and the [CI](../.github/workflows/ci.yml) and [mutation](../.github/workflows/mutation.yml) workflows both pin `d9bdffa4809a71652456e0d16be84871936a03fc`. Acceptance and deployment approval remain outstanding.

## Original adoption

Requests' [round-six report](https://github.com/backbar-dev/examples/blob/12e0d99afc3d564f711f3aa7fe13068b2bf620df/sessions/requests/round-6-report.md) recorded that the kit could not express access limited to an assigned volunteer on the request itself. Circuit issue 97 preserves that finding. The earlier assignment-resource workaround did not give the request and its children a declared assignment rule or show that path in the generated records page.

Circuit PR 137, merged as `b00d5438dcad37866f1da56791bf5068e4f94536`, implements capability `circuit.assigned-record-access`. The capability is declared in Circuit's manifest. The original adoption used Circuit v0.30.1, commit `de35a1871022bf6b4e2a33896f15ff7f29db7478`. That release included the implementation merge. Both reusable workflows pinned that commit at the time. The recorded module checksum was `h1:/vS7RzwKavEDRnxXayQhzjW3cNGV17qTi0vfpG60AcI=`.

The original adoption began with the reviewed Requests tree `7ccae5affa203dd0d29e381642246b013db91816`. That development snapshot already selected the released dependency, but had no published Requests implementation repository. Initialisation replaced the placeholder module path with `github.com/backbar-dev/requests`, set the existing owner in CODEOWNERS and recorded the adoption. Access policy and production queries stayed the same.

## What the tests cover

The app declares `assignee_email` and the volunteer role on `requests` in `backbar.yaml`. Request queries use Circuit's context-bound grants. Comments and status changes inherit request access. The generated [records page](records.md) states that volunteers see only assigned requests. The legacy assignment table remains a migration projection in this saved candidate; it is not declared as an independent authority. Its later removal belongs to the separately ordered removal work.

An agent independent of the app builder authored `internal/web/issue97_independent_test.go`. The two tests use the actual handler with ordinary signed synthetic identities and temporary SQLite files. They check two volunteers with identical roles against assigned and unassigned requests; inherited comment/status visibility and updates; reassignment and removal; continued sender and administrator access; and exact agreement between Circuit's generated records page and the committed page. They leave all controls enabled.

The focused check is `go test -p 1 -count=1 -run '^TestIssue97' -v ./internal/web`. Its execution receipt and logs are retained separately under the originating issue's provenance evidence. A passing result verifies this specific declared-assignment gap. It does not establish mutation-suite coverage, live gateway operation, complete app acceptance or deployment readiness.

## Review status

The adoption remains a candidate until the private adoption PR passes independent review and merges. Keep issue 97 open until then. After merge, the provenance record must name that actual adoption commit and the independent evidence. No intake record is invented: retrospective links here use the original issue and build report. The generated build-history page, reverse capability view and Label Explore component remain cycle 1 stage 7 work.
