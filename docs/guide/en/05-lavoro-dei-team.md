# Team work: board, sprints and time

*Chapter 5 · Video 1:50 · for team leads, developers and anyone who logs hours*

[![Watch the video: Team work (1:50)](../video/05-lavoro-dei-team.en.jpg)](../video/05-lavoro-dei-team.en.mp4)

## In this chapter

- How the work package coming from the project becomes an epic with its stories in the team's backlog.
- How a team lead creates and starts a sprint.
- How a developer moves cards on the team's board and opens a story.
- How to log hours on a story and on the weekly timesheet, and how to submit the week.

## Before you start

- The project's work package must have been accepted by the team lead (chapter 4): the acceptance is what creates the epic on the team's board.
- The team needs a work space with its board (in the example the team "Mobile", space MOB2) and members.
- You need two people: a team lead (Paolo Riva) and a developer (Anna Moretti).
- To move to "In corso", a story must have an assignee.
- To submit the timesheet, the organisation must require approval of hours (it does in the example).
- The column names ("Da fare", "In corso"...) come from the standard story process and stay in Italian in the English interface.

## The case

Demo S.p.A. is a bank and wants to offer **instant payments in the mobile app**. The request has been approved and the project manager, Davide Costa, has already split the work into work packages (chapter 4). The mobile app one has been accepted by Paolo Riva, who leads the "Mobile" team.

Accepting it created the epic **"Instant payments"** on the team's board. It holds five stories: "Transfer confirmation screen" (5 points), "Daily limit" (3), "Outcome notification" (3), "PDF receipt for the transfer" (2) and "Beneficiary name check" (5).

The team has two weeks to deliver the first slice. Paolo has to decide what goes into the sprint and give it a goal. Anna has to do the work, show everyone where she is and, at the end of the week, account for her hours. What the team records here feeds the progress of the project Davide follows.

## What the video shows, step by step

### Paolo plans the sprint

1. **The backlog**
   - *Who and where:* Paolo Riva opens **Delivery → Backlog and sprints** and picks the team "Mobile".
   - *What he sees:* under "Backlog", the five stories of the epic "Instant payments", already estimated in points.
   - *Why:* the backlog is everything the team could do; this is where you decide what to do now.
2. **New sprint**
   - *What he does:* he presses **New sprint**. In "Name" he types "Sprint 1"; in "Goal" he types "Confirm and send an instant transfer".
   - *Why:* a goal in one sentence lets anyone, even outside the team, understand what the sprint is for.
3. **The dates**
   - *What he does:* in "Start" he enters today, in "End" thirteen days later, then presses **Create sprint**.
   - *Why:* a sprint cannot be started without both dates (the system refuses, saying the start and end dates are needed).
   - *What changes:* the sprint is created as "Pianificato" (planned) and empty, above the backlog.
4. **Stories into the sprint**
   - *What he does:* for "Transfer confirmation screen" he opens the "⋯" drop-down at the right of the row and picks **To Sprint 1**. He does the same for "Daily limit" and "Outcome notification".
   - *Why:* these are what the customer sees first and the rules to respect: the confirmation, the limit, the outcome.
   - *What changes:* the sprint header shows "11 pts committed", the load the team believes it can carry.
5. **Start**
   - *What he does:* he presses **Start sprint**.
   - *What changes:* the three stories appear on the team's board, in the "Da fare" column. The first two were already assigned to Anna.

### Anna works on the board

6. **The board**
   - *Who and where:* Anna Moretti opens **Delivery → Team boards**, with the team "Mobile" and the active sprint.
   - *What she sees:* the columns "Da fare", "In corso", "In revisione", "Da verificare" and "Fatto". The sprint's stories wait in the first one.
   - *Why:* the board is the state of the work that everyone can read without asking.
   - *What changes:* each card shows key, title, points and the initials of who works on it ("AM" for Anna Moretti).
7. **Moving a card**
   - *What she does:* she drags the card "Transfer confirmation screen" to the "In corso" column.
   - *Why:* moving the card is how you say "I'm on it". A story without an assignee cannot start (the system puts it back and explains why): that is why Paolo had already assigned the first two.
   - *What changes:* a notice appears at the bottom, "MOB2-… → In corso", with an **Undo** link.
8. **Opening the story**
   - *What she does:* she opens the story from the key on the card.
   - *What she sees:* assignee, sprint, points, the epic it belongs to and the "Hours worked" panel.
   - *Why:* this is where you read everything about a story: current stage, followers, comments and hours.
   - *What changes:* nothing yet; on the right, in the "Work" panel, assignee and sprint can be changed.
9. **Hours on the story**
   - *What she does:* she presses **Log hours**, types "3h" in "Time" (the day is today) and presses **Log time**.
   - *Why:* hours are best logged while the work is fresh. They are the basis of the team's costs.
   - *What changes:* the "Hours worked" panel shows the story's hours.

### Anna closes the week

10. **My work**
    - *Where:* **Delivery → My work**.
    - *What she sees:* under "In progress" and "To do" everything assigned to her, in all spaces, and the work packages of the projects her team works on.
    - *Why:* she knows what comes next without searching the boards.
    - *What changes:* each row has an **Hours** link to log time without opening the story.
11. **The weekly timesheet**
    - *Where:* **Delivery → Timesheet**.
    - *What she sees:* the story "Transfer confirmation screen" is already in the grid, with the three hours on the day she logged them.
    - *Why:* hours logged on the story and hours in the timesheet are the same thing: you never write them twice.
12. **Another row**
    - *What she does:* under "Assigned to you" she presses the "+" next to "Daily limit", types "2h" in the Monday cell and presses Enter.
    - *What changes:* the row enters the grid and the week's total is updated.
13. **Submitting**
    - *What she does:* she presses **Submit to Davide Costa, Paolo Riva**.
    - *Why:* the organisation wants every week approved: the hours feed the costs.
    - *What changes:* the status becomes "Submitted" and the hours are locked until the approver decides. Until then you can take the week back with **Withdraw**.

### Configuration

14. **The rules belong to the team**
    - *What he does:* Paolo opens the board again and presses **Settings**.
    - *Why:* columns, limits and rules are this team's own, not fixed in the product: this is where the work-in-progress limits are set.

## What will ship with the version

Expand **Target release** in the backlog or on the board. If it is missing, check module visibility and whether there is an open plan. Filter by the source plan, select the cards to move and choose the destination. Dragging a card onto a plan adds a link. If you meant to defer it, check whether it is still on the original plan.

Closing a story updates work progress. To check delivery, open its [release](06-rilasci-sicurezza.md) and verify inclusion in the version and the installation environment.

![Mobile team backlog with Target release expanded](../img/05-lavoro-dei-team.en.jpg)

## You can configure this

The process in the video is **the one of this example**: Regia leaves it to the organisation to shape. What is really configurable for this topic:

- **The board's columns**: name, colour, work-in-progress (WIP) limit, which process phases sit in each column, even by type. You change them per team in **Timesheet → Teams and capacity**, starting from a model (Scrum, Kanban, Support).
- **WIP limits**: the board's **Settings** set each column's limit; the column is highlighted when it is exceeded.
- **The phases of stories, tasks and bugs** (and so which transitions are allowed and under which rules): in the process editor, under **Configuration → Types**.
- **With or without sprints**: a continuous-flow team does not use sprints and its board does not show them.
- **Time rules**: in **Timesheet → Rules** you decide whether every week must be submitted and approved, and by whom (the person's team lead, a specific person or an administrator).
- **Story fields** (for example the points) and **automations**: under **Configuration → Fields** and **Configuration → Automations**.

Who can change what depends on roles: organisation settings belong to the administrator, team ones to whoever manages the team.

What configuration does not change is the link between the levels: the project's work package generates the epic, the epic's stories move the work package forward and so the project.

## Good to know

- A story needs an assignee to move to "In corso": without one the move is rejected, with the reason.
- A sprint starts only with a start and an end date. When you close a sprint, unfinished stories move to the next one or go back to the backlog, as you choose.
- Hours logged from the story show up in the timesheet on the day you logged them. You edit the grid by typing in the cells (also `1h 30m` or `45m`) until the week is submitted.
- The timesheet also shows the person's hours on other projects: in the video there are rows from other work, unrelated to the case.
- A submitted week is locked. Before anyone decides you can withdraw it; after a rejection it becomes editable again and you can resubmit.
- The **Only mine** button above the board shows only the cards assigned to you.
- The board's **Sprint** selector switches between the active sprint and the whole space.
- A card shows its own key and, next to it, the key of its epic.
- Each card has a "⋯" menu with the story's actions, including assignment.
- The story's "Work" panel lets you change assignee and sprint without going back to the backlog.
- Cancelled items are not shown on the board: the line above the columns says how many are hidden.
- If the organisation does not require approval, the timesheet saves by itself and there is nothing to submit.

## Learn more

- [How Regia works](../../come-funziona.md) (in Italian): the path from request to production.
- [Work: planning, work management and time](../../sviluppo/lavoro.md) (in Italian)
- [Team boards: own columns and models](../../sviluppo/board-team.md) (in Italian)
- [Timesheets in the approvals engine](../../sviluppo/timesheet-approvazioni.md) (in Italian)
- [Approvals](../../approvazioni.md) (in Italian)

## Next chapter

[Chapter 6: Releases and security](06-rilasci-sicurezza.md)
