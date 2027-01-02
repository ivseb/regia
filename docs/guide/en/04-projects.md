# Projects: from plan to work packages

*Chapter 4 · Video 2:10 · for project managers, the PMO and anyone who needs to see how a project reaches the teams*

[![Watch the video: Projects: from plan to work packages (2:10)](../video/04-projects.en.jpg)](../video/04-projects.en.mp4)

## In this chapter

- How an approved request becomes a project and where you find it.
- How to read the overview, the signal and the plan with its milestones.
- How to split the work into work packages, one per team or supplier, and hand them to the teams.
- How the work package leads to the epic and the stories on the team's board, and from there to progress.

## Before you start

- Start with the [request decision](02-requests.md) and check the [area budget](03-portfolio-budget.md). Project creation can be automatic or manual.
- In the example the people acting are Davide Costa, project manager (role "pmo"), and Paolo Riva, lead of the mobile app team.
- The two changes in the demo generate two work packages. Before adding one manually, check the team and kind of change in [Analysis](02-requests.md). Checks and areas awaiting assessment stay on the request. If the work package estimate differs, review dates and costs with the team.
- Each application has a reference team: it is the one you will find as the work package's owner.
- The project manager must be named on the project (in the example Davide Costa), otherwise the signal warns that a required role is missing.
- The team receiving the work needs a lead (in the example Paolo Riva) and members.

## The case

Demo S.p.A. wants **instant payments in the mobile app**. The request, estimated at €40,000–45,000, has two impacts: the customer mobile app (40 days of work) and the payments module (30 days). The sponsor, Marta Ferri, approved it.

As soon as it was approved, Regia created the project "Instant payments in the mobile app" (with a PRJ-… key). The project manager is Davide Costa, the business owner Luca Neri. The bank wants the new app version, 3.2.0, on a fixed date, with acceptance testing before the release.

Davide has to turn the decision into a plan: phases, milestones, one work package for whoever will do the work (the mobile app team, the payments team, a supplier for the security test) and then follow the signal. The payments team has already started: two of its three stories are closed.

## What the video shows, step by step

### The project born from the request

1. **The project list**
   - *Who and where:* Davide Costa opens **Projects**.
   - *What he sees:* one row per project, with signal, progress and next milestone.
   - *Why:* it is the view of someone coordinating several projects: at a glance he knows where to look.
   - *What changes:* the new project is in the list, though nobody created it by hand.
2. **Opening the project**
   - *What he does:* he opens "Instant payments in the mobile app".
   - *What changes:* the project page opens, at the stage "In pianificazione" (in planning), with the **Avvia l'esecuzione** (start execution) button.
3. **The overview**
   - *Where:* the **Overview** tab.
   - *What he sees:* the signal ("Green"), progress, next milestone, budget and dates.
   - *Why:* it answers "how is the project doing?" without opening anything else. The signal turns amber, for example, when a required role is missing.
   - *What changes:* under the signal appears what needs attention, for example "No deadline: the margin can't be calculated" until the project deadline is set.
   - *Note:* on the right, "People and roles" shows who holds which role (business owner, project manager, sponsor, PMO).

### The plan and the milestones

4. **The Plan tab**
   - *Where:* the **Plan** tab.
   - *What he sees:* the phases (Analisi, Realizzazione, Collaudo, Rilascio) and the work packages on a timeline, with draggable bars.
   - *Why:* this is where the PM adjusts dates; work that depends on something else shifts along with it.
5. **The release milestone**
   - *What he does:* under the "Rilascio" phase he presses **Add milestone**, types "Mobile app 3.2.0 release", picks 31/03/2027 as the date and presses **Add**.
   - *Why:* the bank wants a fixed date: a milestone is a point that does not drift. The milestone "Acceptance testing" (15/03/2027) was already there.
   - *What changes:* the milestone appears in the plan and among the project's links.

### The work packages

6. **The list of work packages**
   - *Where:* the **Work packages** tab.
   - *What he sees:* one work package for the mobile app team ("Mobile app: instant transfer") and one for the payments team ("Payments engine: instant transfers"), born from the request's impacts, each with owner, delivery mode and dates.
   - *Why:* a work package is the part of the work that a team (or a supplier) takes on.
7. **A work package for the supplier**
   - *What he does:* under "Add a work package" he types "Security test by the external supplier", picks the delivery mode **Supplier** and presses **Add**.
   - *Why:* the security test is done by an outside company: with the "Supplier" mode you follow the progress they declare, not stories.
   - *What changes:* the work package joins the list, with no phase, and its next step becomes choosing the supplier.
8. **The next step**
   - *What he does:* in the mobile app work package's row he follows the "Involve the team" link.
   - *Why:* under each title, "Next step" says what is missing and takes you where it gets done.
9. **Involving the team**
   - *What he does:* he presses **Coinvolgi il team** (involve the team).
   - *What changes:* the work package moves to "Proposto" (proposed): now it is up to the team, which can accept it or send it back.

### From the work package to the board

10. **The team accepts**
    - *Who and where:* Paolo Riva, lead of the mobile app team, opens the work package and presses **Accetta il work package** (accept the work package).
    - *Why:* the team must commit: nobody can hand work to a team without its acceptance.
    - *What changes:* the work package becomes "Accettato" and the epic "Instant payments" is created on the team's board.
11. **The next step becomes the board**
    - *Who and where:* Davide again, **Work packages** tab.
    - *What he sees:* the next step is now "Work on the board", linking to the epic.
12. **The first story**
    - *What he does:* he opens the epic, types "Transfer confirmation screen" in "Add story" and presses **Add story**.
    - *Why:* the PM can get the work started, but from here the detail belongs to the team (chapter 5).

### Execution and progress

13. **Starting execution**
    - *What he does:* back on the project, he presses **Avvia l'esecuzione** and confirms.
    - *Why:* with a work package accepted, work can begin; the stage change tells everyone that money can now be spent.
    - *What changes:* the project moves to "In esecuzione" (in execution).
14. **Progress**
    - *Where:* the project overview.
    - *What he sees:* progress comes from the stories the teams close (in the example two of three from the payments team) and the signal says how it is going.

### The work against the plan and the money

- Who: whoever runs the project, or Finance. Where: the project → **Overview** → **Budget and costs**.
- With an approved budget, **Follow progress** appears. From then on Regia tells every month how much work is done compared with the plan, whether it cost more or less than it is worth in the budget, and what it will cost in the end at this pace.
- **Change** sets how the work done is measured: from the plan activities, or with a percentage written by hand.
- **Chart and months** holds the values of each month and the earned value indexes (CPI and SPI), for those who use them.

### Configuration

15. **Check the project rules.** Open **Configuration → Project** to see the default template, gated phases, documents and signers. With permission, choose **Edit** beside **Who approves** to reach the rule.

### Before closing a gated phase

In **Plan**, expand the phase’s signer details. Check documents, conditions and available people. If one signature is enough, any eligible alternative can sign. Joint approval requires all signers. An arrow separates successive steps. If just one person is available, arrange cover with the rule owner or set up a time-limited delegation.

To separate delivery from verification, add a second step with **Independent review**. Assignments and hours recorded against the phase can disqualify a reviewer, including a delegate. Team membership alone does not disqualify someone. **Admin retains full access** and can intervene with a reason recorded in the audit log. [Set up signing responsibilities](11-administration.md).

If you manage the policy, **Add a phase rule** copies the signers from the general case. Put exceptions before the unconditional rule. Check which row matches first in the preview.

**Deployment.** If your organisation reuses change authorisation, operational confirmation may be sufficient. Check for a single request, one authorised change with no open conditions and one [planned production release](06-releases-security.md) with a valid date or open window. Ambiguous references use the ordinary process. You still need to complete the phase gate.

![Project configuration showing phases, gates and the approval rule](../img/04-projects.en.jpg)

## You can configure this

The process in the video is **the one of this example**. In Regia the organisation decides it. What is really configurable for this topic:

- **Project settings** in **Configuration → Projects**: the default template, the progress method (for example weighted by estimates), whether an approved request becomes a project straight away or you create it by hand, whether to use programs.
- **Project roles**: which roles appear (business owner, project manager, sponsor, PMO...), which are required and which are inherited from the request. A missing required role turns the signal amber.
- **Baseline tolerances**: by how many working days a milestone or the end may slip, and by what percentage the budget, before a change request is raised.
- **The project's phases and their transitions**: in the "project lifecycle" process, under **Configuration → Types**.
- **Who approves and above which threshold**: in **Configuration → Who approves** (see [Approvals](../../approvals.md), in Italian).
- **Automations**, for example reminders: in **Configuration → Automations**.

## Good to know

- If "An approved request becomes a project" is off, the project is created by hand from the approved request.
- A "Supplier" work package has no stories: you follow the progress the supplier declares.
- A team must accept the work package before the epic is created on its board. If the team's lead is not who it should be, the work package cannot be accepted: set the "Team lead" on the work package.
- If a milestone falls outside the project's dates the notice "Things that don't add up" appears: either move the milestone or widen the project.
- A project cannot be deleted: it is cancelled.
- Dates of work packages change from the Plan tab by dragging the bars; whatever depends on them shifts along.
- The signal is not a verdict: it explains itself, with the list of what needs attention below it.
- The PM does not decide for the team: after acceptance, stories and sprints belong to the team.
- Once "Proposto", a work package can be accepted only by the team lead named on the work package itself.
- The project stays "In pianificazione" until the PM presses **Avvia l'esecuzione**: before that, the budget is not spent.

## The part of the project: the tool of whoever follows it

The project is the tool of whoever coordinates it and of the business: it shows the whole. The work package is the **part** entrusted to an area, and it is the tool of whoever follows it.

- **Who follows the part.** On the work package page, “Who follows this part” lists the roles that follow it and who holds them. By default they are the team lead and the area PM, whom the team lead appoints from there. Which roles follow a part is up to the organization: it is the capability “Can plan its own part of the project” in Configuration → Organization → Who can do what → Roles on objects.
- **What whoever follows the part does.** Adds activities and milestones inside the part, changes their dates and dependencies, writes the estimate in days and the cost estimate. They do not rename the part, move it to another phase or team, delete it or touch the other parts: that stays with whoever coordinates the project.
- **The accounts of the part.** The cost estimate is written by whoever follows the part; until then the one made on the request for that area applies. The budget share is assigned by whoever coordinates, and the sum of the shares does not exceed the approved budget. “Spent” adds up the costs and hours recorded on the work of the part; “Left” is the share minus spent and committed.
- **The planned cost of the project** is the sum of the cost estimates of its parts.
- **The milestones of the part** are on the work package page and appear among the milestones of the project.
- **The overview of the parts.** On the work packages tab of the project, “Accounts of the parts” shows for each part who follows it, whether it is accepted, estimate, share and spent, with totals and the shares assigned against the approved budget.
- **The budget in tranches.** With “Budget in tranches” on (Configuration → Projects; the “From demand to project” model turns it on) the approved budget of a project is not all available from the start: whoever governs the budget releases it one amount at a time, when they decide to, from the “Released budget” block on the work packages tab. Whoever coordinates assigns shares to the parts within what has been released: if a share goes beyond it, Regia says how much is released and that another tranche must be requested. Shares already assigned stay as they are; the sum of the tranches never exceeds the approved budget. If Finance has set release periods, the money comes in instalments instead: they are shown and released in “Project money”, on the overview ([project funds](../../project-funds.md), in Italian).
- **A part is born to be planned.** A work package born from an area that is only estimated is born “To be planned”: the area must accept it. It is born already started only if a team epic already exists under that area.
- **Accepting is not starting.** The area accepts its part even when the gate of the previous phase is not approved yet: the gate stops the start of the work, not the taking in charge. This applies to the work package phase with the meaning “Accepted” (by default “Accettato”), declared in the process editor.
- **Parts held at a gate.** When the project is running but its parts cannot start because the gate of a phase is not approved yet, the project header says so: how many parts are held, at which phase, how many are already accepted, and the step that unblocks them (“Ask for the gate approval” for whoever plans, “Open the plan” for the others).
- **A gate can open by itself.** If your organisation chose “No signature” in “Who approves”, nobody requests the gate: the plan reads “Opens by itself once these are approved” with the missing documents, and the gate opens as soon as the last one is approved. A phase with no required documents opens once its work is done; if it has no work in the plan either, the person planning presses **Check now**. The project history says that it opened by itself and why, and the project manager gets a notice. There is no waiver to ask for, because nobody could sign it: a document that is not needed is removed from the document plan, and an administrator can switch the gate off by writing the reason.
- **The page of the part is the dashboard of whoever follows it.** It opens on “The part”: progress, expected end and next milestone, spent against the share, open risks; then who follows it, the declared status and the risks of the part. “Plan” shows the part over time (activities, milestones, today), its dates, milestones, activities or epic, deliverables and dependencies. “Accounts” has estimate, share, spent and left, spending month by month and the hours logged per person. “Data” keeps phase, delivery mode, team, application, supplier and estimate in days.
- **The parts you follow.** At the top of Projects, whoever follows one or more parts finds them all together, across all open projects: status, progress, next milestone, how much of the share is left, open risks.
- **The risks of the part.** Whoever follows the part links the risks of their area to the part; whoever coordinates finds them in the project overview together with the project's own.
- **The deliverables of the part.** On a part not entrusted to a supplier, deliverables are added and delivered by whoever follows it; whoever coordinates the project accepts them. With a supplier they stay with contract and progress claims, in the data of the part.
- **Inner milestones and baseline.** The milestones that whoever follows the part sets inside it do not change the scope of the project: born after the baseline they do not open a variation. A contractual milestone does.
- **Whoever follows a part can ask for a variation too.** If the part needs more time or more budget than approved, whoever follows it opens the change request from the project plan (the plan of the part leads there); whoever approves the project decides.
- **If the money changes, one signature is enough.** A change request that asks for a budget different from the approved one is signed together with the new version of the budget it creates: whoever signs the money reads the reason, the new deadline and the parts added or removed, and the same signature changes budget, deadline and baseline. If the answer is no, nothing changes. The amount to write is that of the whole project, over all its years. If the new version cannot leave, the change request stays "To send" and says why. Withdrawing one withdraws the other. Without a new amount, or if the project has no approved budget yet, whoever approves the project decides.
- **A signed budget is not signed again.** When a new version of the budget is approved, the baseline takes the new money by itself, with the same plan, and the history says so. A forecast or spending beyond the tolerance still opens a change request, as before.

## Project documents

Open **Documents** to check each required deliverable, deadline phase and author. Follow the page link to edit it. A controlled page is ready once the required version is approved. For an item without an approver, the author saves a version and marks it complete. Check the phase again before asking for signatures. [Write and share a document](10-documents.md).

## Learn more

- [How Regia works](../../how-it-works.md) (in Italian): the path from request to production.
- [Projects: plan, delivery modes, overview, baseline](../../development/projects.md) (in Italian)
- [Involving the teams](../../development/involve-team.md) (in Italian)
- [Approvals](../../approvals.md) (in Italian)

## The “From demand to project” model

From “Start here”, choosing “Requests and projects” (simple or with controls; or `regia tenant apply-model --slug … --model demand_project`) an organisation can pick a single path from request to project. It can be applied after the other models; requests and projects already started keep their path. It can be applied again: an organisation that applied an earlier version gets the fixes, and requests and projects waiting in the corrected phases move to the new version.

- **The request** goes from “Draft” to “Candidate”, then “Being refined” (whoever takes it on estimates it and prepares the budget), “Budget review” (the sponsor and the bodies required by the thresholds decide here) and “In portfolio”. “Rejected”, “Withdrawn”, “Postponed” (to next year) and “On hold” stay off the path. The request only holds the need, the estimate and the areas touched: technical reviews are done on the project.
- **The project is born by itself** as soon as the request is “In portfolio”, and starts in “Design”. Moving to planning needs someone appointed to coordinate; entering planning opens the work package reviews.
- **Several projects from the same request.** If the work splits into several projects, the request's Summary has **Create another project**: a title and whoever coordinates it are enough. The new project starts without work packages and without the request's budget, which stay with the first one, so nothing is counted twice. The request closes when the last of its projects closes.
- **Who appoints whom.** The project PMO is appointed by members of the governance bodies (for instance the investment committee). The area PM is appointed by the team lead on the work package. The administrator always can.
- **The business requirements document (BR)** is born as a draft with the project, already filled in with the request's objectives, requirements, benefits and scope; the coordinator approves it. Its status and link sit at the top of “The business request” in the overview.
- **Starting against the budget.** The project goes into execution only if the planned cost does not exceed the request's approved budget; otherwise reduce the scope or ask for a new budget version. When the project starts the request follows it; when it closes, so does the request. This is why a request “In portfolio” is not moved to execution by hand: the step asks that the project has started (the `started_projects` fact), and only an administrator can force it. Everyone else is told that the request waits for the project, with an “Open project” link.
- **Starting with the areas.** The project goes into execution only when every area has accepted its part (for conditions: `parts_to_accept`). While one is missing, the transition says to involve the teams that are missing. An organization that does not want this check removes it in the process editor.
- **Closing.** Closing follows the project too: when the last open project is closed the request moves to “Closed” by itself. While one of its projects is open the request cannot be closed by hand and says it waits for the project (for conditions: `open_projects`). While being refined, the portfolio score is optional and the request does not wait for the teams' estimates: each area estimates its part in the project.
- **What stays on the request.** The need (“What is asked”), the data with estimate and budget, the areas touched (applications and teams), the budget approvals, the project's status report and the attachments. Team reviews, requirements, plan and release gate do not show on the request: the requirements of the originating requests are in the project's “Requirements” tab, the rest in the plan and on the applications. A project born without a request gets one in the portfolio when it starts.
- **Areas touched in priority order.** On the request's “Areas touched” tab, whoever can edit the areas puts them in order with the “move up” and “move down” buttons: the order is saved at once and each area shows its place; read-only users see just the number. A cancelled area holds no place, one added later goes last. In the portfolio the order is frozen like the areas. Project parts are created in that order and carry its number: the “Priority” column in the accounts of the parts and the “Business priority” row in the data of the part.
- **The rough estimate over time.** While the request is being refined, its data say from which quarter to which quarter the work is expected (“Rough estimate over time”): without it the budget review cannot be requested. The period shows in “What is asked” and in the summary, the roadmap shows it right away and the project that is born inherits it as its starting window; from there the project plan refines it. For process conditions the facts are `planned_start` and `planned_end`.
- **In the portfolio only the budget of the request changes.** Once the request is in the portfolio, title, description, fields, data and touched areas can no longer be edited: what the business asked for is settled, and the scope changes through a change request of the project. Budget, with its versions, comments, attachments and roles remain. It is a choice of the organisation (“Configuration → Demand”), which the model turns on if nobody ever set it; administrators edit anyway, leaving a trace in the history.
- **The size of the project.** To move from design to planning, whoever coordinates sets the size of the project (large, medium, small) in the project fields. An organisation that does not use it detaches the check from the transition in the process editor.
- **The business acknowledges estimates and plan.** Between planning and execution there is the step “Waiting for the business”: whoever coordinates moves the project there when estimates and plan are ready, and the start belongs to whoever represents the business on the project. If that role is not assigned, the transition says so and leads to “People and roles”.

## Next chapter

[Chapter 5: Team work](05-team-work.md)
