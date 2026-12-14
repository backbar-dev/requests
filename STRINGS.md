# Requests wording for owner review

This is the review inventory for the South Bay Sailing Club demonstration. The footer link **How this was built** and native navigation labels **Home**, **Notes**, **Administration**, **Account**, **Close** and **Sections** have the owner's approval from December 2026. Other wording below is proposed. Sample records are fictional.

## Shared navigation and messages

- Requests. South Bay Sailing Club. Menu. Main. Skip to content. You are signed in as. Member. Volunteer. Administrator. Sign out.
- Privacy. Access matrix. For help, you can contact [club contact address].
- This page could not be found. This request may be unavailable or you may not have permission to open it.
- You do not have access to this page. If you need access, you can contact [club contact address].
- Sign-in is required. This page will be available only after you have signed in. Please return to the home page and sign in from there.
- Return to the home page. Read the access matrix.
- Requests is busy at the moment. Circuit provides the retry explanation.
- Something went wrong on our side. Please try again in a moment.
- The page link is invalid. Please return to the first page.
- Copy a link to this section. Link copied. Back to the top of the page. Top.
- This is a prototype. It is not yet approved to hold the sensitive information it is built for, so please do not enter any real details. This template text is conditional on a health classification and attestation.

## Home and queues

- Club requests. Report a maintenance issue or ask the club a question. You can follow the conversation and confirm when the matter is resolved.
- Send a request. Open requests. Sign in to see requests.
- Try a maintenance request. The wheel on trolley SBSC-TRL-003 has seized. Start with this example from the club’s winter work list. Open the example request.
- My requests. Follow the requests you have sent to the club. You have not sent a request yet.
- Request inbox. Review, assign and follow up requests from club members. There are no requests in this workspace yet.
- Inbox. Unresolved report. Club history. Download CSV. Older requests. [Priority label] priority.
- Unresolved requests. Review requests that are submitted or in progress. There are no unresolved requests.
- CSV column headings are Request, Category, Priority, Status and Updated time.

## Submission

- Send a request. Tell the club what needs attention. Category. Club resource. Request title. Description.
- Use invented details in this demonstration. Keep personal and sensitive information out of the request.
- Send the request. Cancel. Your request has been sent.
- Enter a request title of 1 to 120 characters. Enter a description of 1 to 4,000 characters. Choose a category from the list. Choose a club resource from the list.
- Example title is “Seized wheel on launching trolley SBSC-TRL-003”. Example body is “The wheel on trolley SBSC-TRL-003 no longer turns freely. Please check it before the next working bee.”

## Conversation, triage and resolution

- Request actions. Conversation. Comment. Add comment. Saving your comment… Your comment has been added. Enter a message of 1 to 2,000 characters.
- [Actor] changed the status to [status label].
- Triage. Category. Priority. Volunteer’s club email. Assign maintenance work to a volunteer in this workspace. Leave the field blank to remove the assignment. Save triage. The request details have been updated.
- Enter the volunteer’s club email address. Choose a priority from the list. Choose Maintenance to assign the request to a volunteer.
- Open internal notes. Internal notes. Only administrators in this workspace can read these notes. No internal notes have been added. Internal note. Save the internal note. Your internal note has been saved.
- Change status. Start work. Mark as resolved. Return to in progress. The status has been updated.
- Confirm resolution. Confirm if the club has resolved your request. This closes the request. You have confirmed the resolution and closed the request.
- This status change is no longer available. Check the current status below.

| Label group | Values |
|---|---|
| Category | Maintenance, Administration, General enquiry |
| Resource | No specific resource, Dinghy, Keelboat, Rescue boat, Clubroom, Boat shed, Ramp |
| Priority | Low, Normal, High |
| Status | Submitted, In progress, Resolved, Closed |

## Club history

- Club request history. Read completed cases from previous club seasons.
- Antifouling for Southerly. Keelboat. 4 August 2025. Hollis Tran arranged a winter lift for the club’s keelboat at mooring 3. The hull was cleaned and recoated before the pre-season inspection.
- Leaking racing mark from the race box. Race equipment. 18 November 2025. Owen Barraclough reported that one of the Brannock Point course marks lost air during setup. The race team replaced the valve and checked the remaining marks.
- Wet-weather plan for the junior squad. Clubroom. 21 April 2026. A junior’s parent asked what would happen when Sunday training moved ashore. Benedict Oyelaran sent families the revised training room plan.

## Access and privacy pages

- Who can see requests. Your access depends on your role in the workspace and your relationship to the request.
- Members can open the requests they sent. Volunteers can work on the maintenance requests assigned to them. Administrators can review requests and internal notes in their workspace.
- Requests access matrix. Access by action and role. Action. Member. Volunteer. Administrator.
- Action labels are List or read requests, Send a request, Add a comment, Change status, Confirm resolution, and Triage requests, read or add internal notes, and export the report. Cell labels are Own requests, Assigned maintenance, Workspace requests, Allowed and No access.
- Workspace records require sign-in. People in a different workspace cannot read or change your records.
- Privacy. Requests is a demonstration for South Bay Sailing Club. Use invented details when sending requests or adding comments.
- What the app holds. The app keeps the name and address supplied by the sign-in service, the request and its conversation, its assignment and status history, and any internal notes.
- Who can see it. Members see their own requests. The assigned volunteer can see the maintenance requests allocated to them. Administrators in the same workspace can see requests and internal notes.
- Where it is kept. Each workspace keeps its records in a separate database file. The pilot has status emails switched off while the captured inbox is being connected. An administrator can download a CSV of unresolved requests in their workspace.
- How long it is kept. The demonstration keeps requests while the workspace is retained. The demonstration coordinator can clear an expired workspace. Backup copies follow the server’s retention policy.
- If you have a question about your information, you can contact [club contact address].

## Status email and noticeboard

Status email wording is proposed and delivery is disabled in this checkpoint.

- Subject is “The status of your club request has changed”.
- Plain-text body is “The status of your request has changed to [status label]. You can read the conversation at [request link].”
- Noticeboard wording belongs to the Front desk. Requests emits only `request.submitted` and `request.resolved`, with the optional approved resource key. Keys are `dinghy`, `keelboat`, `rescue_boat`, `clubroom`, `boat_shed`, and `ramp`.

## Development page

- Requests elements. Examples for checking Requests in the development build. Request examples. Request. Category. Status. Check the launching trolley. The trolley is in the boat shed for inspection.
