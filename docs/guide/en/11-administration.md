# People, roles and processes

*Chapter 11 · Video 3:38 · for whoever administers Regia*

[![Watch the video: People, roles and processes (3:38)](../video/11-administration.en.jpg)](../video/11-administration.en.mp4)

## In this chapter

- Bring a person in: invitation, roles, group.
- Change who approves: add a threshold or a step, read «What changes if you publish», publish and go back.
- Look at the processes (phases, transitions, checks) and make a field required with the guided path.
- Know where modules, the second approval and the audit log are.
- At the end, the **map** of everything that can be configured and where: it is the destination of the «You can configure this» sections of the other chapters.

## Before you start

- You need the **Tenant administrator** role. An administrator passes every check: they publish directly, and the reason is recorded in the audit log ([The administrator can do everything](../../admin-ex-officio.md), in Italian).
- Someone who is not an administrator sees the same pages read-only, or only the ones they own ([Configuration owners](../../config-owners.md), in Italian).
- Everything below is Demo S.p.A.'s configuration: phases, fields, roles and approvers are **the organisation's own**, not the product's.

## The case

Matteo Rinaldi joins the mobile team at Demo S.p.A. The administrator must give him access, with the right roles.

The same day Giulia Bassi, from Finance, asks for one more rule: above a certain amount, a budget transfer must also go through her. The administrator adds it, checks it and publishes it. Then, as a test, goes back to the previous version.

## What the video shows, step by step

### 1. People

**Step 1. Configuration.**
- Where: **Configuration**, at the bottom left of the menu. The page gathers every setting by goal («What do you want to do?») and by name search.
- Why: you look for what you want to achieve, not for the technical name of a page.

**Step 2. Organization.**

Under **Configuration**, open **Organization**: **Organization chart**, **People** and **Who can do what**. The **People** list shows each person’s department, what they can do and which group it comes from.

**Step 3. Add a person.**
- Where: **Add person** on the right, above the list. Type the email (`matteo.rinaldi…@demo.test`) and the name, Matteo Rinaldi.
- Why: the person has no account yet; the invitation creates it dormant until accepted.

**Step 4. Role and group.**
- In the same panel tick **Editor** (the everyday role: works on requests, work packages and comments) and join the **Tecnologia** group.
- Even without a directly assigned role, a person can receive permissions from their groups and units. The person's profile shows which permissions they have, where they apply and until when.
- If the person works in one department only, give the assignment on that department. Company membership alone does not extend permissions to every division.

**Step 5. Check before inviting.**

Check the address, group and role. The video stops at **Invite** and closes the form without creating a link. For an actual invitation, give the single-use link only to its recipient.

**Step 6. Who can do what.**
- System roles (Editor, Auditor, Process administrator, Finanza…) cannot be edited: duplicate them and change the copy. A role applies to a person or to a whole group.
- Example: **Finanza** prepares budgets and sees rates. (Role names are organisation data and stay in Italian.)
- **What they find in the menu**, in the role's panel, lists the areas shown to people with that role. Regia suggests, you keep or change it; **Back to the suggestion** starts over. Permissions don't change: the rest is found through search.

Use **Activities** to check who can act in each module. Where there is nobody, choose a person or a group with **Choose who does it**.

In **Roles** or **Groups**, open **Coverage and responsibilities** and check for signers without cover, empty groups and voting bodies that would lose quorum after one absence. Each organisation chooses its own separation of duties rules. A different administrator reviews flagged interventions after the action. Admin retains full authority.

### 2. Who approves

**Step 7. The «Who approves» page.**
- Where: **Configuration** → **Who approves**. One page with every approval flow: requests, projects, budgets, risks, exceptions, gates. Who signs, in which order, above which amount.
- The rules you can manage have an **Edit** button; the others are read-only.

**Step 8. Moves between the items of a budget.**
- The «Moves between the items of a budget» flow is managed by Finanza. Up to €10,000 nobody signs; above it, the PMO does.

Expand **Moves between the items of a budget** and check the active rule before choosing **Edit**.

**Step 9. Add a threshold.**
- **Edit** opens the selectors. **Add a threshold** inserts a row before «Above», with the same approvers as the last one. Type 50000 in the amount field.
- **Add someone who approves together** adds a second signer on the same step: search **Finanza** and choose it. **Add someone who approves next** adds a later step instead.

**Step 10. «What changes if you publish».**
- Before publishing, a box says it in plain sentences: new threshold «Up to €50,000»: PMO; above €50,000: PMO and Finanza. Approvals already open keep the old rules.

**Step 11. Publish.**
- **Publish** makes the rule effective. An administrator publishes directly; for anyone else a second person must approve ([Four eyes](../../four-eyes.md), in Italian).

**Step 12. Previous versions.**
- Under the rule, **Previous versions** lists who wrote each version and when. Every change also lands in the audit log.

**Step 13. «Go back to this version».**
- Next to every version, **Go back to this version** restores the rules of that one. In the video the first one is chosen, the starting version: the «What changes if you publish» box says the €50,000 threshold is gone.

**Step 14. Publish again.**
- Publish: a new version is born with the old rules and the earlier versions stay in the list ([Going back to a previous version](../../restore-version.md), in Italian). In the end the configuration is as it was at the start.

### Cover for a missing signer

For a [protected project phase](04-projects.md), read the steps in order. With **One is enough**, two eligible members of a group can cover for each other immediately. If both signatures are mandatory, choose **Everyone must sign**. For holiday cover use a delegation with start and end dates.

For an independent check, separate delivery and review into two steps. In the second step require one signature and enable **Independent review**. Check the available names in the plan. Contributors can be excluded even if they belong to the review group. Admin can always intervene directly with a reason. The audit log records the intervention.

### 3. Processes

To change the phases, data and links of an item, start from **Configuration** → **How items work**: it is all on one page ([Come funzionano gli elementi](../../elements.md)). The editor in the steps below is for special cases.

**Step 15. The list of processes.**
- Where: **Configuration** → **Processes**. Each kind of item has its own (request, project, story, incident…) with version, active items and owner. The video opens «Ciclo di vita della domanda», the one for requests.

**Step 16. The editor.**
- **Editor** tab: draws the phases and the transitions between them. Changes go to a **draft** (version 5 if the current one is 4); requests keep using the version in force until you publish. **Add a step**, **+ Stage**, **+ New transition**, undo and redo.
- The other tabs: this process's **Who approves**, **Notices**, **Definition**, **Advanced options**.

**Step 17. Checks.**
- Under the drawing, **Checks**: conditions to pass for a transition, for example «cost estimate present». If they are not true, the button stays visible but blocked, with the message.

**Step 18. Make a field required.**
- A small change that can be undone: **Configuration** → **Ready actions** → **Make a field required**. Choose the process (Ciclo di vita della domanda), the phase to enter (**Approvazione**) and the field (**Benefici attesi**).
- **Next** shows the preview in plain words: how many requests change version, which phases. The video stops here: **Back** or closing the page publishes nothing.

### 4. Modules, second approval, audit log

**Step 19. Modules.**
- Where: **Configuration** → **Modules**. Turns whole areas on or off. A module that is off disappears from the menu, from ⌘K search and from pages; data is kept. **Timesheet** can also be turned off on its own: hours, week approvals, reports and rates in Finance disappear; boards, teams and capacity stay.

**Step 20. What needs a second approval.**
- Where: **Configuration** → **Changes awaiting approval**. In «What needs a second approval» you tick the kinds of change that someone who is not an administrator must have approved by a second owner; those without a tick are published right away.

### 5. Check the portal as Luca

In **View as a user**, find Luca Neri, read his profile and choose **Enter as Luca Neri**. Compare the [Business portal](02-requests.md) menu and actions with his actual roles. The bar identifies the simulated person.

**Actions are real.** Use demo data for testing. The audit log identifies both the operator and the simulated person. End the simulation to regain full Admin access.

![Luca’s roles before starting simulation](../img/11-administration.en.jpg)

### 6. Check the audit log

**Step 21. Audit log.**
- Where: **Configuration** → **Audit log**. For each event: who, when and what, in words. Filter by action, area, author and dates; **Verify the chain** checks that no event was altered; **Export to CSV**. The changes just made show up here.

**Step 22. A closing sentence.**
- Roles, approvers, process phases and required fields are this organisation's own: you change them in Configuration.

## You can configure this

This is the map. Everything is under **Configuration**; the search at the top also finds by goal.

| What | Where | Notes |
|---|---|---|
| Departments, people, groups, roles | **Organization** | System roles cannot be edited: duplicate them. Roles on single items have their own page ([Configuration owners](../../config-owners.md), in Italian). |
| Corporate sign-in and two-step verification | **Access and security** | The link with corporate groups is chosen inside each group ([Corporate identity](../../corporate-identity.md), in Italian). |
| Who approves | **Who approves** | Requests, projects, budgets and transfers, risks, requirement waivers, vulnerability exceptions, DevSecOps gates: thresholds, sequential steps, joint signers, deadline in business days ([Approvals](../../approvals.md), in Italian). |
| Versions of a rule | **Who approves** → Previous versions | «Go back to this version» ([Going back to a version](../../restore-version.md), in Italian). |
| Phases, transitions, checks, notices | **Processes** | One process per kind of item; draft and publish; «Put vN back in draft». |
| Required fields | **Ready actions** → Make a field required | Guided path with preview ([Ready actions](../../ready-actions.md), in Italian). |
| Fields | **Fields** | Custom fields of items. At the bottom, the **Reasons for a request**: rename, reorder, remove and add the options offered to whoever opens one. |
| Assessments, requirements, gates | **Assessments**, **Requirements**, **DevSecOps** | Questionnaires, requirements and release rules. |
| Areas of the organisation | **Modules** | On and off, without losing data. |
| Request portal | **Portal** | What requesters see. |
| Calendars | **Calendars** | Business and non-working days, also used by deadlines. |
| Automations | **Automations** | «When… then…» rules ([Automations](../../automations.md), in Italian). |
| Second approval | **Changes awaiting approval** | Which changes by non-administrators wait for a second person ([Four eyes](../../four-eyes.md), in Italian). |
| Audit log | **Audit log** | Area filter; on every page, «Latest changes here» and «Restore these values» ([Change log](../../changelog.md), in Italian). |

In the other guides, every «You can configure this» points to a row of this table.

## Good to know

- An administrator publishes directly and the log notes it («published without a second approval»); anyone else goes through the second approval, if the change is on the list.
- Approvals already open keep the rules they were born with: the new rule applies from now on.
- Invitations are not sent by email: the link is copied and handed over.
- Going back to a version deletes nothing: it creates a new version.

## Learn more

- [Approvals](../../approvals.md) (in Italian)
- [Four eyes](../../four-eyes.md) (in Italian)
- [Going back to a previous version](../../restore-version.md) (in Italian)
- [Change log](../../changelog.md) (in Italian)
- [Configuration owners](../../config-owners.md) (in Italian)
- [Automations](../../automations.md) (in Italian)
- [The administrator can do everything](../../admin-ex-officio.md) (in Italian)

## Next chapter

[Chapter 12: The Voltaria example](12-voltaria-example.md): a whole organisation from start to finish.
