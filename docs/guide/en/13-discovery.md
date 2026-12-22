# Discovery

*Chapter 13 · For anyone who needs to work out what to ask for, alone or in a group*

[![Watch the Discovery walkthrough](../video/13-discovery.en.jpg)](../video/13-discovery.en.mp4)

[Captions](../video/13-discovery.en.vtt) · [Italiano](../13-discovery.md)

## Start with a question

Open **Personal → Discovery**, select **New Discovery**, give it a name and describe the problem. A tenant administrator can enable the module under **Configuration → Modules** and grant creation rights in Discovery settings. Existing organisations start with Discovery disabled.

The owner controls invitations and archiving. Readers see shared material. Editors add notes, meetings, files and leads, write the document, record choices and prepare request drafts. Publishers can also send drafts to Demand and projects within their permissions in the destination module. An administrator can use a logged override for 15 minutes by providing the Discovery identifier and a reason. This includes access to personal sources.

## Now: what you want to understand

A discovery opens on **Now**. Write a note at the top at any time: text is enough and the first line becomes the title. The sections below appear once they have something to tell you.

1. Under **What you want to understand** write the questions you need to answer, one at a time. For example, “Who decides what is urgent?”. Use **Change the order** to put the important ones first.
2. Open a question to write **What we know** and say how far you have got.
3. Use **Leads** to note what to try: a person, an office, a supplier, a former colleague, a document or an idea of your own. Afterwards select **How did it go?** and say whether it is done, you are waiting for an answer or you were sent to someone else. In that case the new lead stays linked to the one that suggested it.
4. **For you today** reminds you of upcoming meetings, answers you have been waiting for and choices to make. **Latest updates** shows what colleagues changed.

If a colleague changes the same text while you are writing, yours is kept: read the new version and choose which one to use.

## Meetings and material

Use **Add** to prepare a meeting, upload a file or paste text.

- **A meeting** holds the people, the area, the date and the questions to ask, which you tick off as you talk. Write notes on the same page. If the call was transcribed, upload its `.vtt` file there: times and speakers are kept in the text.
- **A file** can be Word, PDF, text or a transcript, up to 16 MB. The original stays available next to the extracted text. Pictures and scanned PDFs are not turned into text.
- **Search** finds a word in all the material you can read and opens the exact place. You can filter by type and by person.

A note marked as visible only to you stays yours. Everything else belongs to the group, including people invited later. At the bottom of what you wrote you can share it, make it visible only to you or delete it. Write a separate note if only part of a private conversation should be shared.

## The document

**Document** is the outcome of the discovery: a single page you can read from day one. Each thing you want to understand is a part, in the order chosen under **Now**.

1. The text is the same as **What we know**: write it in the document or on the topic page. Use **Where it comes from** to choose the sources. The document names them by area and date, for example “Claims, 18 November”, never by person. Set the area on the meeting or source.
2. A lead that is still an open hypothesis appears as **Hypothesis, to be confirmed**.
3. **Add a choice to make** compares two or more ideas and who asks for them. When you decide, select **Choose this one**: the date, who decided and the other ideas are kept. **Reopen** puts the choice back on the table. Anyone who can edit the discovery can decide.
4. List what you will ask for under **What is needed**. Requests start here.

Earlier texts stay under **Previous versions** on the topic page. **Download as Word** gives you the document as you see it.

## From the document to requests

1. Select **Create a request from here**, tick the items and select **Create the draft**. The text comes from what you know about those topics. Prepare one draft for each independent decision.
2. Use **Edit** to correct the draft. **More** holds acceptance criteria, applications, an estimate and tasks with dates.
3. **Send to Demand** asks for the unit, the sponsor and confidentiality, and for confirmation that you read the text again. It needs permission to publish. The request arrives in Demand as a draft: complete the mandatory fields and follow the usual submission, budget and approval process.

Notes, meetings, source names and the list of participants stay in the discovery. Requests created from here are listed at the end of the document with their status.

## Review company context

The **Guide me** chat starts from the goal, the group’s sources and what is marked as clear. Regia searches enabled modules using your permissions. Expand the preview to check matches before sending them to the model. The lookup itself does not call the model.

- Architecture and Knowledge supply matching applications, capabilities, dependencies and document excerpts.
- Related work can include requests, projects, requirements, tasks, incidents, risks, tests and changes. Matching applications may include their latest release, versions in production and open CVEs.
- Other active discoveries you participate in can contribute their goal and what is marked as clear. Notes and meetings in those workspaces remain excluded even for administrators.
- Reading code requires an administrator and DevSecOps. In **Discovery settings** enter one repository per line. Use `owner/repository` for an existing GitHub connection. For public projects paste the full address, for example `https://github.com/owner/repository`. This read-only option uses GitHub’s anonymous quota without credentials and leaves pipeline collection unchanged.
- Automatic selection prioritises confirmed application links, then relevant repository names. A single allowed repository is considered directly. You can pick one repository, look up a file or exclude code. Mention a file or function in your question to narrow the results. For public repositories follow a citation to the line at the exact revision used.

Automatic lookup selects up to three repositories. For each, it reads up to eight files from the default branch, follows up to two reference hops and suggests up to three excerpts with commit and line numbers. Missing matches do not rule out an impact. Review refreshed evidence if sources, code or access change.

### Guide me

Open **Guide me** inside a discovery and authorise model use for this chat. Ask, for example, “Which questions should we ask the claims manager?”. Check the citations. The chat uses up to 20 recent shared sources. Private notes stay out.

Use your message to prefill a private note. Closing the chat clears its messages.

AI is optional. If unavailable, check Discovery settings, organisation AI settings, the **Drafts** feature and the remaining budget. Use Discovery settings to suspend only its suggestions. Disabling **Drafts** also suspends brief generation and other drafts throughout the organisation. If Regia reports a billing issue, check your provider account. Manual work remains available.

## Two initiatives, independent decisions

![One deferred request alongside an approved initiative](../img/13-discovery.en.jpg)

The same material can lead to requests with different outcomes. Open a request from the end of the document to see the decision and the project that follows.

For a restricted request, grant participants access to the request separately. Discovery invitations apply only to the workspace. New projects created from restricted requests inherit their visibility, including the plan and work packages. Regia blocks transfers to existing projects with a different access scope. Review older projects with the administrator.

- **Approved**. Open the project created by the workflow or create or link one if required. Resolve outstanding conditions. Review the approved version, match existing work packages, create missing items or skip them. Confirm the transfer once.
- **Deferred**. Revise the text with **Edit** and select **Update the request** while it can still be edited. Resume its approval process independently.
- **Changed in Demand**. Compare the request and original version. Regia blocks automatic overwrites and handover of mismatched material.

Archiving preserves history. Disabling Discovery leaves previously created requests and projects in place under their own permissions.

[All guides](README.md)
