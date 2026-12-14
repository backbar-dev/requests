---
title: Assigned-record adoption
summary: Source and verification evidence for Requests' adoption of Circuit's assigned-record rule.
---

# Assigned-record adoption

This is a development adoption record for Circuit issue 97. It is not a new clean-room build, a complete acceptance result or permission to deploy Requests.

Requests' [round-six report](https://github.com/backbar-dev/examples/blob/12e0d99afc3d564f711f3aa7fe13068b2bf620df/sessions/requests/round-6-report.md) recorded that the kit could not express access limited to an assigned volunteer on the request itself. [Circuit issue 97](https://github.com/uppertoe/vps-app-kit/issues/97) preserves that finding. The earlier assignment-resource workaround did not give the request and its children a declared assignment rule or show that path in the generated records page.

[Circuit PR 137](https://github.com/uppertoe/vps-app-kit/pull/137), merged as `b00d5438dcad37866f1da56791bf5068e4f94536`, implements capability `circuit.assigned-record-access`. The capability is declared in Circuit's manifest. Requests selects [Circuit v0.30.1](https://github.com/uppertoe/vps-app-kit/releases/tag/v0.30.1), commit `de35a1871022bf6b4e2a33896f15ff7f29db7478`; the implementation merge is an ancestor of that release. Both reusable workflow pins select the same release commit. The module checksum is `h1:/vS7RzwKavEDRnxXayQhzjW3cNGV17qTi0vfpG60AcI=`.

The app declares `assignee_email` and the volunteer role on `requests` in `app.yaml`. Request queries use Circuit's context-bound grants. Comments and status changes inherit request access. The generated [records page](records.md) states that volunteers see only assigned requests. The legacy assignment table remains a migration projection in this saved candidate; it is not declared as an independent authority. Its later removal belongs to the separately ordered removal work.

The source began with the previously reviewed Requests tree `7ccae5affa203dd0d29e381642246b013db91816`. That development snapshot already selected the released dependency, but had no published Requests implementation repository. Initialisation changes its placeholder module path to `github.com/backbar-dev/requests`, sets the existing owner in CODEOWNERS, and records the adoption. No access policy or production query is changed by this initialisation.

An agent independent of the app builder authored `internal/web/issue97_independent_test.go`. The two tests use the actual handler with ordinary signed synthetic identities and temporary SQLite files. They check two volunteers with identical roles against assigned and unassigned requests; inherited comment/status visibility and updates; reassignment and removal; continued sender and administrator access; and exact agreement between Circuit's generated records page and the committed page. They leave all controls enabled.

The focused check is `go test -p 1 -count=1 -run '^TestIssue97' -v ./internal/web`. Its execution receipt and logs are retained separately under the originating issue's provenance evidence. A passing result verifies this specific declared-assignment gap. It does not establish mutation-suite coverage, live gateway operation, complete app acceptance or deployment readiness.

The commit containing this adoption record identifies the consumer source. Until its private adoption PR is independently validated and merged, the consumer adoption is a review candidate and issue 97 remains open. After merge, the provenance record must name that actual adoption commit and the independent evidence. No intake record is invented: retrospective links here use the original issue and build report. The generated build-history page, reverse capability view and Label Explore component remain cycle 1 stage 7 work.
