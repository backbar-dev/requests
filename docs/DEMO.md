# From a club rule to a working enquiry

South Bay Sailing Club lets community groups ask to hire its clubroom. Two groups can ask for the same time. The committee checks the calendar and replies to each group. **Closing the enquiry means the member has an answer.** The club records the booking separately.

## Start with the shared club database

Each installation uses one SQLite file. For an existing campus, start from a consistent copy of its own request file. Keep the original file and the shared starter database separate for rollback. Requests refuses a starter database, even an empty one, and stops before migration if a campus still holds rows in `notes`. Leave those files intact. The administrator’s `internal_notes` are separate. Existing migrations keep their names and checksums. See Circuit v0.33.0 for the retired server settings.

The South Bay image includes [six fictional requests](../cmd/seed/testdata/requests.sql). Each reset dates the conversations to the previous week and moves both hire enquiries to a coming Wednesday. Ordinary installations start without these examples.

On the administrator’s inbox, choose **Compare overlapping enquiries**. The committee finishes at 10 am but needs the room until 10.30. The next group starts at 11 but wants to set up at 10.15. Open the proposed reply to see the effect of moving the whole event by 15 minutes. The link disappears once no open enquiries on this page overlap.

### Resetting the public South Bay example

Run the pinned image with `-demo-data` and no network. Set `PUBLIC_URL=https://requests.demo.backbar.run` and `SQLITE_PATH=/data/app.db`. Mount a new, empty directory at `/data`, writable by the app user. The command refuses other addresses and existing databases. It can replace its interrupted work at `app.db.demo-new` without disturbing the server’s files. It migrates the database, loads and checks the examples and records a new random generation. Use the file only after the command succeeds.

On the first start at the demo address, Requests prepares the same examples if the database is missing. The operator schedules the reset and drains both serving copies before switching datasets. Keep the same generation on restart. The demo refuses to serve without a valid generation.

Leave a reply open across a reset. Sending it should open a fresh start page and leave the new conversation unchanged, even if the request numbers match. Open the request again, send a new reply and retry it. The reply should appear once. The value in the form identifies the dataset. The gateway and Circuit still check who can send the reply.

## Try both sides

In the shared demo, submit a room enquiry and switch to the administrator from that conversation. Reply, then switch back to the member to read the answer. A supporting browser reopens the conversation if it appears on the new account’s first inbox page. Without scripts, after a reset, or when the conversation is absent, the inbox stays open.

Use fictional details. In the local walkthrough, open Member and Administrator in separate tabs. Both views use the same temporary records. The walkthrough simulates the roles and form submissions. Restarting it clears the records.

1. As a member, choose **Hire the clubroom** and submit the example. Keep the request open.
2. Send a second enquiry for the same day from 11 am to noon. Choose **Allow time to set up or pack up** and enter 10:15 am for arrival. The events run at different times, but the groups need the same room for 15 minutes.
3. As administrator, open **Inbox** and preview one of the overlapping enquiries. Follow the link to the other and compare the two groups’ needs. The comparison covers open enquiries on the current page. The club still needs to check its calendar.
4. Open the first enquiry, choose **Start work**, add a comment with the answer and mark the enquiry as resolved.
5. Return to the first member tab. Choose **Check for replies** if necessary. If the reply settles the question, choose **I have the answer I need** and **Close enquiry**. Otherwise, ask a follow-up question. The committee can return the enquiry to work.

## Adapt the example

Ask your coding assistant to open this repository. Describe a rule you know from your own organisation. For example, you could start with this prompt.

> Read README.md, AGENTS.md and docs/DEMO.md. Our hall seats 40 people with tables or 60 with chairs alone. Show me where the app would ask about seating, how it would handle a group of 41 asking for tables, and what the committee would see. Ask me about any missing rules before changing the code. Keep the calendar decision with the committee.

The current clubroom form allows up to 60 people including organisers. The seating rule in the prompt is a proposed change. A useful test would show that 40 people can choose tables, 41 can choose chairs, and a refused enquiry keeps the member’s other answers.

## Follow the code

| Club decision | Where to look |
|---|---|
| What the member enters | [Room form](../internal/web/templates/_room.html) and [initial values and corrections](../internal/web/handlers.go) |
| Which times count as overlapping | [Melbourne time and comparison rules](../internal/web/mail_dev.go) and [examples including adjacent times](../internal/web/room_compare_test.go) |
| How a request is saved and closed | [Submission, progress and confirmation](../internal/store/requests.go) |
| How a comment moves the request up the inbox | [Shared comments and internal notes](../internal/store/thread.go) |
| How a reply reaches the screen without replacing a draft | [Conversation templates](../internal/web/templates/_requests.html) and [draft tests](../internal/web/draft_test.go) |

The published South Bay demo includes the clubroom enquiry. The separate practice mailbox is available in the development build. The local walkthrough renders the app’s Go templates with Label’s Chartroom theme and uses a separate SQLite form harness. It does not exercise the full server, real sign-in, role enforcement, scheduled reset or external delivery. The [pilot report](../BUILD-REPORT.md) records an earlier implementation. See the [current development status](../README.md#development-status) before attempting integration.

## Choose work at a committee meeting

As administrator, open **Unresolved report**. **Next to start** suggests a submitted request from this page. The committee can change the priority under **Triage**. Save the change and return to the report. At the same priority, the earliest submission comes first even if a newer one has just received a comment. Choose **Start work** and return to see the next suggestion. Requests in progress remain on the report until resolved.

Choose **Check replies** on a submitted request to read a member’s correction before starting work. If the committee reopens a resolved request, the preview includes comments made since the last resolution. **Open conversation** shows the history.

## Report a repair

From the member inbox, choose **Try a maintenance request**. Edit the description and send it. The committee can start work from the unresolved report. Return to the member inbox and choose **Follow the boat shed repair**. The shortcut follows the latest matching request on the current page until closure. Changing the title, resource or category takes it out of the example. The request remains in the list.

While a comment is saving, the comment field and send button pause together. If the connection drops, choose **Check for replies** to see whether the comment arrived. The draft stays in place. Clear it if the conversation already shows your comment.

If you change triage and then choose **Start work**, the browser prompts you to save or discard the changes first. Internal notes open in a separate tab while you have unsaved changes. With JavaScript off, save triage before leaving the form.

To match a member’s request with a committee preview, compare the last six characters of the request ID. If two IDs on the same page end alike, the preview links show both IDs in full. Open the conversation to check the whole ID before replying.

For a quick comparison, open the two member examples at `/requests?hire=morning#clubroom` and `/requests?hire=setup#clubroom` on the same Melbourne day. Each link opens a fresh editable form. Submit both, then preview either enquiry in the committee inbox. The second group needs to set up before the first group leaves.

Preview the second group’s enquiry and choose **Draft a reply with these times**. Moving the event to 11:15 am gives the group its full 45 minutes to set up after the first group leaves. Edit the question and send it as a comment. The suggestion uses only open enquiries on this page. Check the club calendar and any later messages before offering a time. Sending the comment leaves the requested times unchanged.
