<p><img src="docs/logo.svg" alt="" width="56" height="56"></p>

# Regia

**One self-hosted platform for the whole journey of a change: from the business request to production, with the budget, the risks, the tests and the audit evidence in the same place.**

Demand and portfolio management, stage-gate SDLC, projects, work management, knowledge, DevSecOps, compliance (DORA, NIS2, ISO 27001, GDPR) and enterprise architecture — as a single Go binary that runs its own Postgres. Your data stays on your servers.

[Website and documentation](https://ivseb.github.io/regia/) · [Italiano](README.it.md) · [What's new](docs/whats-new.md) · License: [AGPL-3.0-only](LICENSE)

![The assistant answering with links to the items it found](docs/img/assistant.webp)

## Why Regia

Large organisations usually spread one change across many tools: requests in one, projects in another, tickets in Jira, tests in ALM, changes in ServiceNow, applications in LeanIX, controls in a GRC suite. Regia keeps them in **one data model**, so a request links to the budget that pays for it, the risks and controls it touches, the code that implements it, the tests that verify it and the applications it lands on.

- **Self-hosted and simple to run.** One binary (or one Docker image) that starts and manages its own Postgres. Multi-tenant, isolated by Postgres row-level security.
- **Built for regulated companies.** Release certification per change, audit trail, live controls with automatic evidence, DORA/NIS2 catalogues, business continuity, periodic access reviews.
- **Connects to what you already use.** GitHub, GitLab, Gitea, ServiceNow and ALM/Quality Center (read-only), a push API for any pipeline, corporate sign-in with OIDC and SCIM.
- **Optional AI, with your provider.** Claude (also via AWS Bedrock or Google Vertex in the EU), OpenAI, Gemini or a model on your own network (Ollama). It proposes, people confirm, with the same permissions as the person asking. Every feature works without it.

## What's inside

| Area | Highlights |
|---|---|
| **Demand and portfolio** | Request portal with catalogue, versioned processes with stage-gates and approvals, assessments and scorecards, portfolio cockpit, hierarchical budget, automations |
| **Projects and work** | Projects above epics with Gantt, baselines and change requests; team boards, backlog, sprints, timesheets; import from Jira, YouTrack and CSV |
| **DevSecOps** | Dashboard of what is running with its vulnerabilities, releases linked to the items they contain, release notes, «in production since…», release certification, release gate, SBOMs and vulnerabilities, DORA metrics |
| **Tests** | Test plan with step-by-step cases, cycles, JUnit from the pipeline, migration from ALM with history — or keep ALM and read it |
| **Risk and compliance** | Risk register, controls with automatic evidence, regulatory catalogues, incidents, DPO view, auditor space, business continuity (BIA, RTO/RPO) |
| **Enterprise architecture** | Capabilities, applications, dependencies as a graph, impact analysis, C4 diagrams |
| **Knowledge** | Private drafts, search, versions, inline comments, controlled documents, PDF and DOCX exports |

<table>
<tr>
<td><img src="docs/img/release.webp" alt="A release page with new features, fixes and release notes"></td>
<td><img src="docs/img/certification.webp" alt="A release certification with the ServiceNow approval and the ALM tests"></td>
</tr>
<tr>
<td><img src="docs/img/test-cycle.webp" alt="A test cycle with progress, outcomes and an open bug"></td>
<td><img src="docs/img/continuity.webp" alt="Business continuity: inconsistencies, missing BIAs, tests and plans"></td>
</tr>
</table>

## Try it in one command

The demo image starts with sample organisations already filled in: requests, projects, releases, tests, risks, an AI assistant with a fake provider.

```bash
docker run -d --name regia-demo -p 127.0.0.1:8080:8080 ghcr.io/ivseb/regia:demo
```

On first start Regia restores the sample data packaged with the image. Subsequent starts keep your changes on the same volume. Once the container is healthy, open <http://localhost:8080> and sign in as `admin@demo.test` with the password `prova-locale-2026!`. The demo uses public development passwords: use it only to try Regia, never with real data.

## Quick start

With Docker (the image includes Postgres 18):

```bash
docker run -d --name regia -p 8080:8080 -v regia-data:/data --stop-timeout 60 ghcr.io/ivseb/regia:latest
```

On an empty instance, wait for the service to start and read the one-time setup code in a private terminal.

```bash
docker exec -it regia cat /data/keys/setup.code
```

Open Regia locally or over HTTPS. Enter the code within one hour and create the first organisation. The first account administers both the instance and the organisation. Sign in to choose pilot modules, prepare access and test approval routes. Existing administrators can resume the guide under **Settings → Start here → Setup**.

Alternatively, create the organisation from the command line. The command prompts for the password.

```bash
docker exec -it regia regia tenant create --data /data --slug acme --name "ACME Inc." --admin-email you@example.com --platform-admin
```

Then open <http://localhost:8080> and sign in.

Prebuilt binaries for Linux and macOS are attached to each [release](https://github.com/ivseb/regia/releases): they need the Postgres binaries (16 or later) in the `PATH` or in `REGIA_PG_BIN`. To build from source you need Go, Node 24 with pnpm and Postgres:

```bash
make web build   # interface and binary in bin/regia
make seed        # sample organisations "demo" and "altro" (builds the development binary bin/regia-dev)
make run         # runs bin/regia-dev, http://127.0.0.1:8080; production builds use bin/regia
```

Operations, backups, upgrades and keys: [docs/operations.md](docs/operations.md).

## Documentation

- The hands-on guides in [English](docs/guide/en/README.md) and [Italian](docs/guide/README.md) follow a request from idea to production. Each language includes 13 chapters and 13 captioned videos. Chapter 12 covers the illustrated Voltaria case study. [Chapter 13](docs/guide/en/13-discovery.md) follows two requests from the same interviews through separate decisions.
- **How things connect**: the objects, who uses them and a glossary, in [docs/how-it-works.md](docs/how-it-works.md).
- **Administration, connectors and APIs**: installing, running and connecting Regia, in [`docs/`](docs/).
- **For developers**: how the code is built, module by module, from [docs/development.md](docs/development.md).

Everything is published at <https://ivseb.github.io/regia/documentazione/>. Apart from the hands-on guides the documentation is written in Italian; the interface is available in Italian and English.

## Contributing

Bug reports and ideas are welcome in the [issues](https://github.com/ivseb/regia/issues). For now the repository does not accept external code contributions: see [CONTRIBUTING.md](CONTRIBUTING.md). Security issues: [SECURITY.md](SECURITY.md).

## License

[AGPL-3.0-only](LICENSE), © 2026 Ivan Sebben. Third-party components: [NOTICE](NOTICE) and [docs/license.md](docs/license.md).
