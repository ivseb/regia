# Hands-on guides

The thirteen chapters follow a request from idea to production. Start with the task you need. Chapters 1–11 include twelve captioned videos, with two on security and releases. The Voltaria case closes the series with fourteen screenshots. [Read in Italian](../README.md).

**Before trying a task**, check the organisation, role and enabled modules. Demo S.p.A. supplies its own process names and catalogue entries, some in Italian. Each recording uses a separate exercise. Use your own item keys even when titles match.

## Chapters

1. [A first look](01-first-look.md) · Find your priorities in To do and search for a key with Ctrl+K or ⌘K.
2. [From request to approval](02-requests.md) · Submit from the Business portal, distinguish checks from planned work and follow the project after the sponsor signs.
3. [Portfolio and budget](03-portfolio-budget.md) · Compare scenarios, capacity and allocations. Measure benefits after delivery.
4. [Projects: from plan to work packages](04-projects.md) · Assign work packages from impacts. Check signer coverage and independent review.
5. [Team work: board, sprints and time](05-team-work.md) · Plan stories from the epic, start the sprint and log time.
6. [Releases and security](06-releases-security.md) · Follow security decisions, plan a version and check delivery and certification in two videos.
7. [Testing: cases, plans and runs](07-test.md) · Follow a release to its UAT cycle, compare revisions and report a defect from a failed step.
8. [Risks, incidents and compliance](08-risks-compliance.md) · Classify an incident, preview a threshold and trace evidence for a control.
9. [Architecture: catalogue, dependencies and diagrams](09-architecture.md) · Check coverage and dependencies, generate a C4 diagram and compare a variant with the catalogue.
10. [Documents and knowledge](10-documents.md) · Draft privately, share, search, export to PDF or DOCX and track reading confirmations.
11. [Administration: people, roles and processes](11-administration.md) · Check roles, signatures and rules. View the portal as a user and return to Admin.
12. [A year of work: the Voltaria example](12-voltaria-example.md) · Follow fifteen requests worth €9.5 million through acceptance testing and release.
13. [Discovery and Vision](13-discovery.md) · Follow two requests from the same interviews, one approved and one deferred.

## Follow along on your own machine

The guides use the sample organisation "Demo S.p.A.", which ships in the demo image:

```bash
docker run -d --name regia-demo -p 8080:8080 ghcr.io/ivseb/regia:demo
```

Open <http://localhost:8080>. Every sample person signs in as `<name>@demo.test` (for example `dm@demo.test` for the demand manager, `sponsor@demo.test` for the sponsor) with the public demo password given in the [README](../../../README.md#try-it-in-one-command). Each chapter says who to sign in as.

The sample data is in Italian (request titles, phase names): the interface around it follows your browser language.

## How the videos are made

The videos are not recorded by hand: a script drives the interface on the sample data and films it, in English and in Italian. When the interface changes they are regenerated. See [`web/guide/README.md`](../../../web/guide/README.md) (in Italian).
