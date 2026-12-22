# Discovery and Vision

*Chapter 13 · For analysts, business owners and project managers*

[![Watch the Discovery walkthrough](../video/13-discovery.en.jpg)](../video/13-discovery.en.mp4)

[Captions](../video/13-discovery.en.vtt) · [Italiano](../13-discovery.md)

## Start with a question

Open **Personal → Discovery**, select **New Discovery**, give it a name and describe the problem. A tenant administrator can enable the module under **Configuration → Modules** and grant creation rights in Discovery settings. Existing organisations start with Discovery disabled.

The owner controls invitations and archiving. Readers see shared material. Editors add notes, meetings, files and leads and work on drafts. Publishers can also confirm content and prepare handover within their permissions in the destination module. An administrator can use a logged override for 15 minutes by providing the Discovery identifier and a reason. This includes access to personal sources.

## Now: what you want to understand

A discovery opens on **Now**. Write a note at the top at any time: text is enough and the first line becomes the title. The sections below appear once they have something to tell you.

1. Under **What you want to understand** write the questions you need to answer, one at a time. For example, “Who decides what is urgent?”. Use **Change the order** to put the important ones first.
2. Open a question to write **What we know** and say how far you have got.
3. Use **Leads** to note what to try: a person, an office, a supplier, a former colleague, a document or an idea of your own. Afterwards select **How did it go?** and say whether it is done, you are waiting for an answer or you were sent to someone else. In that case the new lead stays linked to the one that suggested it.
4. **For you today** reminds you of upcoming meetings, answers you have been waiting for and choices to make. **Latest updates** shows what colleagues changed.

If a colleague changes the same text while you are writing, yours is kept: read the new version and choose which one to use.

## Meetings and material

Use **Add** to prepare a meeting, upload a file or paste text.

- **A meeting** holds the people, the date and the questions to ask, which you tick off as you talk. Write notes on the same page. If the call was transcribed, upload its `.vtt` file there: times and speakers are kept in the text.
- **A file** can be Word, PDF, text or a transcript, up to 16 MB. The original stays available next to the extracted text. Pictures and scanned PDFs are not turned into text.
- **Search** finds a word in all the material you can read and opens the exact place. You can filter by type and by person.

A note marked as visible only to you stays yours. Everything else belongs to the group, including people invited later. At the bottom of what you wrote you can share it, make it visible only to you or delete it. Write a separate note if only part of a private conversation should be shared.

## Vision and initiatives

1. Use **Vision** to define outcomes and boundaries. Use **Open points** for questions and decisions. Record requirements, assumptions, dependencies and acceptance criteria in **Analysis**.
2. To get help from the AI assistant, select the purpose and the sources. Check the goal and confirmed contributions before authorising a model call. Inspect the citations and edit the draft before sharing it. Personal analysis may include private notes or individually authorised context. Its output cannot be turned directly into shared content.
3. Save versions as you go. You can export the reviewed material to PDF or DOCX.

## Review company context

**Personal analysis with automatic context** starts from the goal, selected sources and confirmed records. Regia searches enabled modules using your permissions. Expand the preview to check matches before sending them to the model. The lookup itself does not call the model.

- Architecture and Knowledge supply matching applications, capabilities, dependencies and document excerpts.
- Related work can include requests, projects, requirements, tasks, incidents, risks, tests and changes. Matching applications may include their latest release, versions in production and open CVEs.
- Other active discoveries you participate in can contribute their goal and confirmed Vision. Interviews in those workspaces remain excluded even for administrators.
- Reading code requires an administrator and DevSecOps. In **Discovery settings** enter one repository per line. Use `owner/repository` for an existing GitHub connection. For public projects paste the full address, for example `https://github.com/owner/repository`. This read-only option uses GitHub’s anonymous quota without credentials and leaves pipeline collection unchanged.
- Automatic selection prioritises confirmed application links, then relevant repository names. A single allowed repository is considered directly. You can pick one repository, look up a file or exclude code. Mention a file or function in your question to narrow the results. For public repositories follow a citation to the line at the exact revision used.

Automatic lookup selects up to three repositories. For each, it reads up to eight files from the default branch, follows up to two reference hops and suggests up to three excerpts with commit and line numbers. Missing matches do not rule out an impact. Review refreshed evidence if sources, code or access change.

### Guide me

Open **Guide me** inside a discovery. The panel suggests a next step based on progress. Type “Open Vision” to navigate without a model call. Authorise model use for this chat and ask “Which questions should we ask the claims manager?”. Check the citations. The chat uses up to 20 recent shared sources. Private notes can be selected in personal analysis on the page.

Use your message to prefill a private note. **Prepare team draft** runs a separate analysis with the goal, confirmed records and common sources only. Chat history, code and personal matches stay out of the team draft. Review, edit and save it. Confirmation and release to Demand still require human decisions. Closing the local chat clears its messages.

AI is optional. If unavailable, check Discovery settings, organisation AI settings, the **Drafts** feature and the remaining budget. Use Discovery settings to suspend only its suggestions. Disabling **Drafts** also suspends brief generation and other drafts throughout the organisation. If Regia reports a billing issue, check your provider account. Manual work remains available.

## Two initiatives, independent decisions

![One deferred request alongside an approved initiative](../img/13-discovery.en.jpg)

Under **Initiatives**, create a candidate for each decision. Give each one a brief, acceptance criteria, a preliminary estimate and proposed work packages. Dated work packages appear on the preliminary Gantt chart.

Confirm the contents, select the candidates and review exactly what will leave Discovery. Check the requesting unit, sponsor and confidentiality setting. Saving creates drafts in Demand. Complete any mandatory fields and follow the usual submission, budget and approval process. Destination permissions apply to the released content. Source transcripts and Discovery membership remain separate.

For a restricted request, grant participants access to the request separately. Discovery invitations apply only to the workspace. New projects created from restricted requests inherit their visibility, including the plan and work packages. Regia blocks transfers to existing projects with a different access scope. Review older projects with the administrator.

- **Approved**. Open the project created by the workflow or create or link one if required. Resolve outstanding conditions. Review the approved version, match existing work packages, create missing items or skip them. Confirm the transfer once.
- **Deferred**. Revise this brief, confirm a new version and update the same request when editable. Resume its approval process independently.
- **Changed in Demand**. Compare the request and original version. Regia blocks automatic overwrites and handover of mismatched material.

Archiving preserves history. Disabling Discovery leaves previously created requests and projects in place under their own permissions.

[All guides](README.md)
