# Architecture: catalogue, dependencies and diagrams

*Chapter 9 · Video 2:43 · for architects and technical leads who need to know what breaks if a system stops*

[![Watch the video: Architecture: catalogue, dependencies and diagrams (2:43)](../video/09-architecture.en.jpg)](../video/09-architecture.en.mp4)

## In this chapter

- Register a new application in the catalogue.
- Declare who depends on whom: API calls, data read, services used.
- Run an impact analysis on the Map: who is affected by an outage.
- Generate a C4 diagram, design a variant and compare it with the catalogue.

## Before you start

- The Architecture module must be on and you need permission to edit the architecture (in the sample data: the architect, `arch`). People who cannot edit see the pages but not the create buttons.
- The applications the new one connects to must already be in the catalogue. In the example: "App mobile clienti" and "Modulo pagamenti".
- To add a database to a diagram the technology catalogue needs at least one technology of category "database" (the example has PostgreSQL).

## Finding your way in Architecture

The area opens on the **Map**: one box per logical asset, with its applications inside, the lines between those that talk to each other and the external services. Click an application to see what it does, which technologies it runs on, who answers for it and who it talks to; **If it stops, who is affected?** paints in red everything that would feel the stop. Colours can show criticality, the end of support of the technologies, who can reach the application, who answers for it or what you plan to do with it. With more than 150 applications, lines appear only for the one you pick: look for it with **Find** and the map zooms in on it. When many applications have no logical asset, their boxes are split by team.

Next to it are **Applications** (the list, with the filters that matter, search and groups), **Logical assets** (the products and services the company knows, each with the applications that make it work) and **External services**. The other pages (dependencies, capabilities, diagrams, rationalization, continuity, teams, settings) are under **More views**.

### An application's page

- **Overview**: what it does, which technologies it runs on, linked documentation, what it talks to, what needs fixing, who answers for it and how much it matters. Change each item where you read it, with **Change**.
- **Work**: projects, requests and incidents touching it now.
- **Code and releases**: repositories, version in production, pipeline, code quality.
- **Security and continuity**: vulnerabilities, risks, regulations and recovery times.

On the right, **Right now** sums up in a few lines what the other areas know about the application; each line opens the tab that tells the story. The video was recorded before this reorganisation: the steps are the same, some pages open from a different place.

## The case

Demo S.p.A. is a bank. It wants to offer customers "Instant payments in the mobile app", shipping with the release "App mobile 3.2.0". The transfers will go through a new component, the "Instant payments gateway".

Before touching payments, the architect Elena Conti has to answer a simple question: if the gateway stops, who is affected? In a bank the answer decides which tests to run, what to tell customers and what the emergency plan looks like. Elena does not want to answer from memory: she wants the answer to live in Regia, up to date, so that whoever comes after her can find it too.

Elena registers the gateway, records its dependencies, assesses the impact on the map and generates a C4 diagram. She then tries adding a notification service in a variant.

## What the video shows, step by step

### 1. The catalogue

**1. Elena opens Architecture.**

- Who: Elena Conti (architect).
- Where: "Architecture" in the menu, the "Applications" tab.
- What: The list of applications: what they do, who answers for them, which technologies they run on, how many others they talk to. The gateway is not there.
- The map and C4 diagram use applications and relationships from the catalogue.
- After: Nothing changes yet: this is the starting point.

Under **More views → Capability** open **Ownership and direct coverage matrix**. Find the business function and the applications that directly support it. Under **Applications**, open **Check catalog data** and check any missing owners or dependencies with the teams. Under **Logical assets**, check which applications belong to the same service. If a link is missing on the map, leave the area marked **To assess** on the [request](02-requests.md) until the team confirms the impact.

**2. She presses "New application".**

- Who: Elena.
- Where: The "New application" button above the table (only people who can edit the architecture see it).
- What: A form opens with name, code, owner team, criticality, kinds of data and critical function.
- Why: Register first, link afterwards: a link needs two items that already exist.
- After: The form stays open above the table.

**3. She types the name and the code.**

- Who: Elena.
- Where: The "Name" and "Code" fields.
- What: Name: "Instant payments gateway". Code: GW-BIST.
- Why: The code is short and recognised everywhere, even on the map; it must be unique among applications.
- After: Nothing yet: it is saved at the end.

**4. She sets the criticality and the critical function.**

- Who: Elena.
- Where: The "Criticality" selector and the "Critical function (DORA)" checkbox.
- What: Criticality "critical", box ticked.
- Why: The gateway moves customers' money: criticality and the DORA flag show on the map and in the filters, and let people single out what matters most.
- After: Nothing yet.

**5. She presses "Create".**

- Who: Elena.
- Where: The "Create" button.
- What: The form closes and the gateway's row appears in the table.
- Why: The catalogue is the single source: from now on the application can be linked.
- After: The application gets a key assigned by the system and the stage "Attiva"; it has no team and no links yet.

#### The services you do not own

The catalogue holds what runs on your side. What runs elsewhere is in the **External services** tab: subscriptions, services your applications call, other people's code in the pages of your sites. Each row says what data it sees, who is responsible for it, who uses it and what is missing. The guide is in [External services](../../devsecops.md#servizi-esterni) (in Italian). This tab is not in the video.

### 2. The dependencies

**6. She opens "Dependencies" and presses "New dependency".**

- Who: Elena.
- Where: "More views" → "Dependencies", then "New dependency". You can also add a link from the application's page, under "What it talks to".
- What: A form opens with Source, Relation and Target.
- Why: A dependency says who uses whom: the impact analysis follows that direction.
- After: Nothing yet.

**7. First link: the app calls the gateway.**

- Who: Elena.
- Where: The "Source", "Relation" and "Target" fields, then "Add".
- What: Source: "App mobile clienti". Relation: "chiama le API di" (calls the APIs of). Target: "Instant payments gateway".
- Why: The customer app will use the gateway's APIs: a stop of the gateway reaches them.
- After: The table has one more dependency.

**8. Second link: the gateway depends on payments.**

- Who: Elena.
- Where: The same fields.
- What: Source: "Instant payments gateway". Relation: "dipende da" (depends on). Target: "Modulo pagamenti".
- Why: The gateway does not move money on its own: it rests on the payments module.
- After: The two new rows are in the table, with clickable names.

### 3. The map and the impact

**9. She looks for the gateway on the map.**

- Who: Elena.
- Where: The "Map" tab, "Full network, with capabilities and suppliers" among the other actions, the "Find" field (type the name and press Enter).
- What: She types "Instant payments gateway".
- Why: The map shows the whole catalogue: searching takes you straight to the item you care about.
- After: The gateway is highlighted and the "Impact analysis" panel opens.

**10. She reads "What depends on this item".**

- Who: Elena.
- Where: The "Impact analysis" panel on the right.
- What: The list says who would feel a stop: the mobile app, the "App mobile" asset and the linked business capabilities, each with its distance.
- Why: This is the answer to the opening question: who is affected.
- After: The "Download CSV" button takes the list into a request or an incident.

**11. She reads "What it depends on".**

- Who: Elena.
- Where: The same panel, the section below.
- What: The payments module.
- Why: To know what the gateway needs in order to work, not only who needs it.
- After: The "Levels" selector sets how far to look.

### 4. The C4 diagram

**12. She opens "Diagrams" and picks the application.**

- Who: Elena.
- Where: "More views" → "Diagrams", the "Generate from an application or an asset" form.
- What: Application or asset: "Instant payments gateway". Level: "Container".
- Why: "Container" shows the application's services and databases; "Context" the systems it exchanges data with; "Components" is generated from a logical asset.
- After: A level that is not allowed is disabled and says why.

**13. She presses "Generate the diagram".**

- Who: Elena.
- Where: The "Generate the diagram" button.
- What: The diagram opens: the person who uses the system, the gateway, the mobile app and the payments module.
- Why: Regia works it out from the catalogue and keeps it up to date; nobody draws it.
- After: A saved diagram exists: choosing the same thing again opens this one.

**14. She reads "Where the boxes come from".**

- Who: Elena.
- Where: The box above the diagram.
- What: It says how much data it found per source: two dependencies, zero DevSecOps services, zero databases, zero technologies.
- Why: A sparse diagram is not broken: the catalogue lacks data. The box says which.
- After: For each empty source there are links to add the data.

**15. She adds a linked system.**

- Who: Elena.
- Where: The "Add from the catalog" panel, then "Add a linked system".
- What: "The other system": "IAM / SSO". Protocol: OIDC. Then "Add the dependency".
- Why: The gateway signs customers in through IAM.
- After: The message "Dependency added: the diagram has been recalculated." appears and IAM is a new box. The dependency is in the catalogue: Dependencies and the Map show it too.

**16. She adds a database.**

- Who: Elena.
- Where: "Add a database or a technology".
- What: "Technology": PostgreSQL. Then "Add to the application".
- Why: Databases are the technologies of category "database": in the diagram they are a box of their own.
- After: The database appears and the "database" row of the sources box goes from zero to one.

**17. The result.**

- Who: Elena.
- Where: The diagram.
- What: Gateway, IAM, payments module and database.
- Why: It is the answer for the team, and for whoever asks again in six months.
- After: The diagram stays among the saved diagrams.

![C4 diagram showing the gateway and connected systems](../img/09-architecture.en.jpg)

Use the map to identify teams for the [project](04-projects.md) and applications to check during an [incident](08-risks-compliance.md).

### 5. Compare a variant

Adding IAM and PostgreSQL from C4 updated the shared catalogue. To discuss a service still awaiting approval, Elena chooses **Design a variant**. The copy contains the C4 systems. Actors and technologies stay in the original view.

1. Under **Origin and comparison** choose **Design**. Enter “Payment alerts” under **Proposed name**, click **Insert shape** and **Save**.
2. Select **Compare** and look for “Payment alerts” under **Changes from catalog**. Orange shapes and arrows stay in the drawing. You can show the team your proposal without changing the map.
3. Stop at the comparison for this exercise. If the team approves the change, check whether the application already exists. Use **Match existing** or, with the appropriate permissions, **Create in catalog**. To register a dependency, link both ends to the catalogue, check the direction and confirm **Register dependency**.

![Comparison of the catalogue and the Payment alerts proposal](../img/09-architecture-variant.en.jpg)

To find the drawing from a work item, save the view. Under **Linked work**, enter the key of a request, project, work package, [document](10-documents.md), test or change and click **Link to view**. In **View history**, **Restore** creates a new revision of the drawing. The current catalogue and links to work are preserved.

## You can configure this

The case shown is an example: the relation types, the technologies and the thresholds are this organisation's own, and you change them under "Architecture" > "Settings" (visible only to people who can edit the architecture). You can configure:

- **Relation types** (such as "calls the APIs of" or "depends on"): the name in both directions, which kinds of item it can link, the category (dependency, composition, capability) and the attributes (protocol, criticality, data exchanged, data classification). You can add types and archive them.
- **The technology catalogue**: name, version and category (for example "database"). Technologies of category database appear as a box of their own in diagrams.
- **Analysis thresholds:** the item types that are nodes of the graph, the days of notice before end of support, and the threshold from which duplicates between applications are counted.
- **Roles and permissions:** who can edit the architecture and who can only read it.
- The catalogue can also be loaded from CSV (applications, dependencies, capabilities), with a dry run first.

What you do not configure is the rule behind the C4 diagrams: they are always derived from the catalogue; links and technologies are added to the catalogue.

## Good to know

- To reposition an item or hide an actor, save the view. To explore a possible dependency, draw it in a variant.
- The direction of a dependency matters: "A calls the APIs of B" means A depends on B. When B stops, A is affected.
- An application with dependencies or linked requests cannot be deleted: it is closed through its process.
- The code of a deleted application stays reserved and cannot be reused.
- The "Components" diagram is generated only from a logical asset and "Container" only from an application: the other level is disabled and says why.
- Some names in the sample data, such as the relation types, are in Italian even in the English interface.

## Learn more

- [How Regia works](../../how-it-works.md) (in Italian): how the objects relate.
- [Enterprise architecture: API, sample data and tests](../../development/enterprise-architecture.md) (in Italian)
- [Business continuity](../../continuity.md) (in Italian): the continuity block of critical applications.
- [Configuration owners](../../config-owners.md) (in Italian): who can change settings.

## Next chapter

[Documents and knowledge](10-documents.md): the instant payments project page and the team's reading confirmation.
