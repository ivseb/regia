# A year of work: the Voltaria example

*Chapter 12 · 15 minutes · for anyone who wants the whole journey in a single case*

These 14 archive screenshots follow a year at Voltaria, a fictional company. They preserve the case data and the Italian menus used at the time. This is an illustrated chapter. Follow the linked videos to repeat the steps in the current interface.

- Start with [To do and global search](01-primo-sguardo.md) to find a key within your permissions.
- Compare a [portfolio scenario](03-portafoglio-budget.md) with the approved plan. In the [project](04-progetti.md), check who can sign and who can perform an independent review.
- For business requirements, check the author in the document plan. A [private draft](10-documenti.md) stays visible only to its author until shared.

## The case

**Voltaria S.p.A.** is a consumer electronics chain: an e-commerce site, a customer app, 120 shops. For 2026 management has set aside **6 million euros** for IT. The business asks for more than **9**, with fifteen requests: instalment payments at checkout, PCI DSS compliance for payments, two-hour pickup in store, new tills.

In a year like this, Regia's job is to hold six questions together:

1. What is the business asking for, and what does it cost?
2. What fits in the money available, and who decides?
3. What becomes a project, and who works on it?
4. How much has been spent against how much has been done?
5. Was what goes to production tested?
6. When something goes wrong, is there a record of what was done?

The people in the case:

| Who | Role | What they do |
|---|---|---|
| Silvia Caruso | marketing director | asks, then approves as sponsor |
| Marco De Luca | demand manager | triage, estimate, ranking |
| Alberto Vitale | finance | fiscal year, budget, costs |
| Francesca Rinaldi | PMO | approves, runs the committee |
| Stefano Colombo | CIO | chairs the committee |
| Laura Marchetti | project manager | plan, status reports, documents |
| Luca Marini | developer | board, hours |
| Marta Benedetti | QA | test cases and cycles |
| Irene Palumbo | releases | release and certification |
| Tommaso Villa | incidents | the Black Friday incident |
| Federica Monti | risk | assesses and treats |

## 1. The house: the applications

Before the requests comes the catalogue: what the company runs on. Voltaria loaded its fifteen applications from a CSV file, each with its owning team, its criticality and the kind of data it handles. Eight are flagged as critical functions. From here on, every request, release, incident and risk says *which* application it touches, and Regia knows whose it is.

![Voltaria's application catalogue: code, team, criticality, data, stage](../img/voltaria/applicazioni.jpg)

More: [chapter 9, Architecture](09-architettura.md).

## 2. The business asks

Silvia Caruso opens request **DEM-1 "Instalment payments at site checkout"** from the portal: today, above 500 euros, the basket is often abandoned, and competitors offer instalments. She writes what is needed, for whom, the expected benefit (about 6 million in extra revenue) and by when.

Marco De Luca, the demand manager, finds it in "To do". He takes it on, names the sponsor, asks the teams involved how much work it is (here E-commerce Web and Orders and integrations) and fills in the assessment. The request page always shows three things: **where it stands** on its path, **what has to happen now** and who does it, **what comes next**.

![Request DEM-1: the stages, "What I do now", who is involved, the work that comes out of it](../img/voltaria/richiesta.jpg)

More: [chapter 2, From request to approval](02-richieste.md).

## 3. The ranking and the cut line

Fifteen requests, 9.5 million in estimates, 6 million available. The **Portfolio** page puts them in order: legal obligations (PCI DSS 4.0, accessibility) come first with their deadlines; the others follow the assessment score and the value-to-cost ratio. Every position says *why* it is there ("below DEM-4: not an obligation").

The **cut line** marks how far the money goes. You move it by hand to try a scenario: what gets in if I postpone this one, what drops out if I add that one. This is the screen you prepare the committee discussion with.

![The portfolio: available budget, ranking with score, estimate, deadline and running total, cut line](../img/voltaria/graduatoria.jpg)

More: [chapter 3, Portfolio and budget](03-portafoglio-budget.md).

## 4. The year's budget

Alberto Vitale, in finance, opened fiscal year 2026 with a ceiling of 6 million and split it by area: 2.8 million to the shop network, 1.3 to IT, 1 to marketing, 400 thousand to logistics, 200 thousand to customer service, 300 thousand in reserve.

Every approved request commits the allocation of its area. For each area the page shows allocated, committed, spent and remaining, and it does not hide problems: here the remaining ceiling is **330 thousand euros negative**, because the data warehouse budget (1.1 million) was approved without an area. Regia flags it at the top of the page, with the link to fix it.

![Budget by area: ceiling, allocated, committed, remaining per area, and the warning about the budget without an area](../img/voltaria/budget.jpg)

## 5. Who decides: sponsor, PMO, committee

Voltaria wrote its rule in **Who approves**: up to 100 thousand euros the sponsor is enough; up to 400 thousand it takes sponsor and PMO; above that the Investment Committee decides too. Regia applies the rule on its own: each person finds in "To do" only the decisions that are theirs, with the amount, the score and the position in the ranking.

The committee meets in Regia. The session of 4 December had six items on the agenda. Three examples of how it went:

- **DEM-1, instalments at checkout** (650 thousand euros): approved.
- **DEM-5, two-hour pickup in store** (900 thousand euros): approved *with conditions*. It starts with a pilot in 20 shops and a budget cut to 600 thousand; the extension comes back to the committee.
- **DEM-7, new app with loyalty card** (800 thousand euros): postponed, pending a single plan with marketing.

Attendance and quorum are recorded; the minutes are compiled from the decisions and, once approved, can no longer be changed.

![The committee session: agenda with decisions, attendance and quorum, minutes](../img/voltaria/seduta.jpg)

More: [chapter 3, Portfolio and budget](03-portafoglio-budget.md) and [chapter 11, Administration](11-amministrazione.md).

## 6. From request to project

On approval, DEM-1 becomes project **PRJ-16** without anyone copying it over: description, sponsor, a budget of 650 thousand euros and one work package per team involved all come from the request. Laura Marchetti, the project manager, starts from there.

The project page holds progress and money together. Right now it says: progress 8%, 324 thousand euros spent out of 650 thousand. The proposed status is **amber**, and the reason is written out: budget 50% spent with 8% of the work done. This is the kind of signal that usually surfaces only at the end of the quarter.

![Project PRJ-16: stage, proposed status with its reason, progress, next milestone, budget](../img/voltaria/progetto.jpg)

In the Voltaria case each of these teams has a change to deliver. In the [Analysis tab](02-richieste.md) of a new request you can also identify checks that stay out of the plan.

The plan is a Gantt chart with the phases (analysis, build, testing, release), the teams' work packages, the milestone "Instalments live in production" and the approved baseline under each bar, to see how far things have moved.

![The plan of PRJ-16: phases, work packages, milestone and baseline](../img/voltaria/piano.jpg)

More: [chapter 4, Projects](04-progetti.md).

## 7. The teams' work

The E-commerce Web team lead accepts the work package and the epic appears on the team board, with its stories: the instalment simulator in the basket, the "Pay in instalments" option among the payment methods, sending the application to the finance company, the outcome page. The team works as usual, in sprints; the project sees progress without asking anyone for a report.

![The E-commerce Web team board with the active sprint](../img/voltaria/board.jpg)

Luca Marini logs his hours on the weekly timesheet, straight onto the stories he worked on. With the team's rate, those hours become the project's internal cost, next to the supplier invoices loaded by finance.

![The weekly timesheet: hours per item and per day, total against capacity](../img/voltaria/ore.jpg)

More: [chapter 5, The teams' work](05-lavoro-dei-team.md).

## 8. Testing and release

Marta Benedetti, QA, writes case **TC-1 "The customer chooses Pay in instalments and gets the approved outcome"** and opens the test cycle for version 2.14.0 of the site, linked to the change number. At the third step the finance company's outcome is not read: the step fails, and from there bug **WEB-10** is born, already described and already on the team board.

![The test cycle: planned cases, result, bugs found](../img/voltaria/collaudo.jpg)

Irene Palumbo plans release **E-commerce site 2.14.0** to production for 15 December: it holds the items going out, the release notes write themselves, and the certification gathers tests and bugs. Whoever approves the change sees that there is a failed case and an open bug, before and not after.

![Release 2.14.0: status, change, items included, release notes](../img/voltaria/rilascio.jpg)

More: [chapter 7, Testing](07-test.md) and [chapter 6, Releases and security](06-rilasci-sicurezza.md).

**Repeat the check today.** In [Releases → Planning](06-rilasci-sicurezza.md), search for 2.14.0. Compare planned work with the declared contents. Open the [acceptance tests](07-test.md) for the same version and check TC-1 and WEB-10 before using the certification.

## 9. The Black Friday incident

On 27 November at 9:12, 38% of card payments fail: 4,200 orders not completed in 95 minutes, 310 thousand euros of impact. Tommaso Villa opens incident **INC-1** on the Payments application.

Regia does the surrounding work that gets forgotten in those moments: it classifies the incident with the organisation's criteria (customers affected, duration, economic impact), sees that the applications involved handle personal data and alerts the DPO, opens the notifications with their deadlines, and does not allow closing until the post-mortem is there.

![Incident INC-1: stages, impact and criteria, alert to the DPO, linked application](../img/voltaria/incidente.jpg)

## 10. The security risk

A penetration test finds card numbers in clear text in the Payments service logs. Security reports it; Federica Monti, the risk manager, assesses it on the matrix: **inherent 20, critical**, above the threshold. She chooses to mitigate, writes the plan (mask the numbers, delete the historical logs, a new test before release 2.14.0), and sets owner and due date. The expected residual drops to **8, medium**.

The risk is linked to the Payments application and to the PCI DSS project: whoever opens either one sees it.

![Risk RIS-1: stages, inherent and residual assessment, treatment, plan, due date](../img/voltaria/rischio.jpg)

More: [chapter 8, Risk, incidents and compliance](08-rischi-conformita.md).

## 11. Project documentation

Every 2026 project has its page in the **Projects 2026** space: status, decisions, open points. Keys written in the text (PRJ-7, RIS-1) become links with title and status, and the item mentioned shows in turn the documents that talk about it. Pages written elsewhere are imported from a zip of Markdown files.

![The project page in the Projects 2026 space, with links to the project and the risk](../img/voltaria/documento.jpg)

More: [chapter 10, Documents and knowledge](10-documenti.md).

## What is left at the end

An auditor who comes in at year end, read-only, reconstructs everything without asking anyone: who asked for what, who approved it and under which rule, what it cost, what was tested before going out, how the incident was handled. Every action is in the audit log, with author and time, and the chain of hashes can be verified.

## It can be configured

What you have seen is **Voltaria's** way of working, not Regia's. Almost every step is a choice of the organisation, which an administrator changes from the interface without writing code:

- **The stages** of a request, a project, a risk or an incident, and what it takes to move from one to the next.
- **Who approves**: the 100 and 400 thousand euro thresholds, the roles involved, the order, when the committee is needed.
- **The committees**: which bodies exist, who votes, the quorum.
- **The assessment**: the scorecard criteria and their weight in the ranking.
- **The budget**: the tree of areas, the periods, the reserve, the team rates.
- **Fields and item types**, roles and permissions, which modules are on.
- **The criteria** for classifying incidents and the risk matrix.

A smaller company can have two stages and a single approver; a bank can add compliance steps. Every rule change can be tried before it is published ("What changes if you publish") and stays in the change log. How to do it is in [chapter 11, Administration](11-amministrazione.md).

## Further reading

- [How Regia works](../../come-funziona.md): the concepts on one page.
- [Approvals](../../approvazioni.md): the "Who approves" rules.
- [Hands-on guides](README.md): all the chapters.
