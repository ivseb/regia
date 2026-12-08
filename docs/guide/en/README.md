# Hands-on guides

Learn Regia one topic at a time. Each chapter follows a real task from start to finish, with the people who do it: a short captioned video, and the same steps in writing if you prefer to read. Also available [in Italian](../README.md).

The chapters follow a request from the idea to production. Read them in order, or open only the one your role needs.

## Chapters

1. [A first look](01-primo-sguardo.md): the menu, your to-do list and how things connect. For everyone.
2. [From request to approval](02-richieste.md): the portal, triage, the teams' reviews, the sponsor's decision. For requesters and demand managers.
3. [Portfolio and budget](03-portafoglio-budget.md): the ranking, the cut line, scenarios, the budget by area. For the PMO and finance.
4. [Projects: from plan to work packages](04-progetti.md): the project born from a request, the plan, milestones, work packages. For project managers.
5. [Team work: board, sprints and time](05-lavoro-dei-team.md): the board, the backlog, the sprint, the timesheet. For teams.
6. [Releases and security](06-rilasci-sicurezza.md): what needs a decision, the dashboard, vulnerabilities and exceptions, releases and certification. For release and security people.
7. [Testing: cases, plans and runs](07-test.md): test cases, the cycle, step-by-step results, the defect. For testers.
8. [Risks, incidents and compliance](08-rischi-conformita.md): the risk register, an incident and its notifications, controls, the access review. For risk and compliance.
9. [Architecture: catalogue, dependencies and diagrams](09-architettura.md): applications, who depends on whom, the map, C4 diagrams. For architects.
10. [Documents and knowledge](10-documenti.md): spaces, pages, links to items, read confirmations. For everyone.
11. [Administration: people, roles and processes](11-amministrazione.md): people and roles, who approves, processes and rules, the change log. For administrators.
12. [A year of work: the Voltaria example](12-esempio-voltaria.md): the whole journey in one case, from twelve requests worth nine million to a release in production.

## Follow along on your own machine

The guides use the sample organisation "Demo S.p.A.", which ships in the demo image:

```bash
docker run -d --name regia-demo -p 8080:8080 ghcr.io/ivseb/regia:demo
```

Open <http://localhost:8080>. Every sample person signs in as `<name>@demo.test` (for example `dm@demo.test` for the demand manager, `sponsor@demo.test` for the sponsor) with the public demo password given in the [README](../../../README.md#try-it-in-one-command). Each chapter says who to sign in as.

The sample data is in Italian (request titles, phase names): the interface around it follows your browser language.

## How the videos are made

The videos are not recorded by hand: a script drives the interface on the sample data and films it, in English and in Italian. When the interface changes they are regenerated. See [`web/guide/LEGGIMI.md`](../../../web/guide/LEGGIMI.md) (in Italian).
