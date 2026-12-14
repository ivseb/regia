# Risks, incidents and compliance

*Chapter 8 · Video 2:38 · for incident, risk and compliance teams*

[![Watch the video: Risks, incidents and compliance (2:38)](../video/08-rischi-conformita.en.jpg)](../video/08-rischi-conformita.en.mp4)

After the Mobile app 3.2.0 release, instant payments at Demo S.p.A. stopped for 40 minutes. The story passes through three pairs of hands. Stefano Longo, the incident manager, classifies the incident and reads the notification deadlines. Federica Gatti, the risk manager, records the risk the incident revealed. Laura Greco, the compliance officer, follows the control that keeps it in check, and Franco Bassi, the auditor, reads the access review that gives the proof.

## In this chapter

- Classify an incident and read the notification clock.
- Record a risk, assess it and choose the treatment.
- Link a control to the risk and find it in Compliance.
- Read a closed access review and its evidence.

## Before you start

- Risks, incidents and compliance are organization modules and must be switched on. The menu then shows **Risks and incidents** and **Compliance**.
- Roles: **Incident manager** to manage incidents, **Risk manager** for the risk register, **Compliance officer** for controls. The **Auditor** reads everything and changes nothing.
- The applications must exist in the catalogue (here "App mobile clienti" and "Modulo pagamenti"), and so must at least one control in Compliance.
- For the access review you need a closed campaign: whoever manages it creates it under **Configuration → People and access → Access review**.
- The **DORA** regime is switched on in **Risks and incidents → Configuration**. In the sample organization it is active, which is what you see in the video. If a regime's scheme is not active, classification creates none of its mandatory notifications.

## The case

After the Mobile app 3.2.0 release, customers of Demo S.p.A. could not send instant transfers for 40 minutes. The incident was detected two hours ago. It affects 120,000 customers (14%), with an estimated economic damage of EUR 150,000 and reputational harm. The customer mobile app and the payments module are impacted.

For a bank subject to DORA, an outage like this is not just a technical problem. The regulations require the incident to be classified and, if it is major, notified to the authority within deadlines that start at **detection**. Then comes a harder question: why did it happen? Every instant transfer goes through one payment provider. That is a risk, and it has to be recorded, assessed, treated and tied to a control that shows how it is kept in check.

## What the video shows, step by step

### The incident (Stefano, incident manager)

1. **He opens "Risks and incidents", Incidents tab.** He sees the incident "Instant payments unavailable for 40 minutes", stage **Rilevato** (detected): no classification and no deadline. *Why:* until it is classified, no mandatory notification is open.
2. **He opens the incident.** The **impacted applications**, the customer mobile app and the payments module, were linked when it was recorded. *Why:* from them Regia works out who is affected and what depends on what.
3. **Details tab, "Impact and criteria".** Downtime (40 minutes), clients affected (120,000, 14%), economic impact (EUR 150,000) and reputation. *Why:* these are the figures the regulations use to decide whether an incident is serious.
4. **He presses "Classifica" (Classify).** Regia applies the regimes that are on, here DORA, and shows under **Regulatory classification** which criteria are met. *What changes:* the incident moves forward and Regia works out what to notify.
5. **He reads the "Regulatory notifications".** Each notification has its deadline. The clock starts at detection, not at classification, and later notifications wait for the previous stage. *Why:* classifying late does not buy time.
6. **He scrolls and reads that regimes are switched on in configuration.** DORA is active here; NIS2 and the thresholds are configuration matters (see below).
7. **He opens the crisis view** with **Open the crisis view**. The clock, the impact on applications, the decisions and the notification draft are on one screen, phone included. Regia prepares the draft but sends nothing: a person sends it.

### The risk (Federica, risk manager)

8. **She opens the Risks tab and presses "New ICT risk".** She sees the pattern: one provider carries every instant payment.
9. **She writes "Risk" and "Description".** Title "Single-provider dependency for instant payments", description "Every instant transfer goes through one payment provider: if it stops, customers cannot pay". She picks **Inherent likelihood** 4 and **Inherent impact** 4. *Why:* the inherent assessment is the risk before any control.
10. **She picks the "Exposed application", Modulo pagamenti, and presses "Create risk".** The risk then also shows on the module's page.
11. **She reads the register.** The risk scores 16 out of 25, above the **attention threshold**: it needs a decision.
12. **She opens the risk, Details tab, then "Assess and treat".**
13. **She enters residual likelihood 2 and residual impact 3, the "Treatment" "mitigate", and writes the "Treatment plan"** ("Contract a second payment provider and test the failover"). She saves. *Why:* the residual is what is left once the controls work; the plan says how to get there (you can also add a **Treatment due date**).
14. **She links the control.** In "Application, asset, supplier or control to link" she searches GRC-6, business continuity of critical functions, and presses **Link**. The control shows under **Treatment controls**. *Why:* a treatment without a control that carries it out stays a promise.

### The control and the proof (Laura, compliance officer; Franco, auditor)

15. **Laura opens "Compliance", Controls tab.** Control GRC-6 now answers to a risk and to DORA.
16. **She opens the control.** She sees its owner, how often it is checked and the valid evidence that supports it.
17. **Franco opens "Configuration → People and access → Access review".** He reads every campaign without being able to change anything.
18. **He opens the campaign "Q4 access review: channels team".** Every entry was confirmed or revoked, and nothing is left to decide.
19. **He follows the evidence.** On closing, the outcome became compliance evidence: its code, for example EVI-12, is a link. *Why:* the auditor can follow every result to the record that proves it.

The video ends with a caption saying that regimes, criteria and deadlines are this organisation's own and are changed in Configuration.

### After the video: the life of the incident

After classification the incident moves on through its stages: **Prendi in carico** (take charge), **Segna come risolto** (mark as resolved), then the post-incident review (postmortem) and closure. The **Details** tab holds the timeline, the postmortem and the corrective actions. An open incident with no update for four hours asks for one in the crisis view.

### What changes after each step

| Step | What is created or updated | Who sees it |
|---|---|---|
| Classify | Regulatory classification and notifications with deadlines | Incident managers; the risk dashboard |
| Create risk | A register row, scoring 16 out of 25 | The risk manager; the exposed application's page |
| Assess and treat | Residual score (2 by 3), treatment and plan | The risk owner |
| Link | The control under **Treatment controls** | The compliance officer, who sees it on the control |
| Campaign closed | A compliance evidence record (for example EVI-12) | The auditor, on the control that receives it |

## Who decides what

- **Stefano** decides the classification and which notifications to prepare.
- **Federica** decides how to treat the risk and proposes acceptance of what is left. Whoever asks for an acceptance does not decide it: someone else decides in the **Approvals** tab.
- **Laura** decides which controls support the regulations and which evidence is missing.
- **Franco** does not decide: he reads, and can follow every result to its evidence.
- The **risk owner** is a named person, who answers for the deadline.

### Try a threshold before changing it

In **Risks and incidents → Configuration → Matrix**, users with permission to edit the matrix can choose **Edit** and try an attention threshold. The preview counts visible open risks using residual risk when available and inherent risk otherwise. In the video Federica leaves without saving.

If a risk changes band, open it and check who decides on treatment. Keep the decision, any exception expiry date and evidence of the control as separate records. For example, an access review shows who checked permissions. For cover during an absence, see [Who approves](11-amministrazione.md).

![Threshold preview for open risks](../img/08-rischi-conformita.en.jpg)

## You can configure this

The incident, risk and review shown are **the example's own**. In Regia regimes, criteria, deadlines, matrices, thresholds and roles belong to the organization and are changed with no technical help. For each item you find where, and who can do it (you need the permission "Manage ICT risks and vendors"; schemes also for those who manage incidents).

### Risks and incidents → Configuration

- **Which regulations apply to the organization.** The **DORA** checkbox switches on the DORA labels on critical functions, the DORA classification scheme and the notification fields (LEI, type of entity). Switching it off deactivates the scheme; notifications already created do not change.
- **Classification schemes** (the supplied ones, DORA and NIS2, which organizations adapt). Each is switched on or off and has: a **reference** (the citation, never the text of the regulation), **criteria** (conditions on the incident's facts: clients affected, downtime, data loss, economic impact, critical function…), an **outcome rule** (for example "major" or "significant") and **notification milestones**.
- **Deadlines.** Each milestone has a term in hours or days from **detection**, **classification** or another milestone. **Preview on an incident** shows a scheme's outcome before you save it.
- **Risk matrices.** For each matrix (the default is 5 by 5) you choose the number and names of the **Likelihood** and **Impact** levels, the score **bands** (contiguous from 1 to the maximum, with a name and a tone) and the **attention threshold**. You can create a new matrix, for example for suppliers.
- **Notice periods and the information register.** Days of notice for contracts and for reviews and treatments, hours of notice for notifications, columns and order of the register export.
- **Residual risk acceptance.** A policy made of rules: above a residual score threshold, certain roles (risk owner, risk committee) decide, in one or more steps. Whoever asks does not decide.
- **Export and import** the whole configuration as JSON, to move it between environments.

### Elsewhere

- **Processes.** Risks and incidents have a process like any element: phases, transitions and rules are changed under **Processes** ([Automations](../../automazioni.md), in Italian). Rules can react to events such as a risk being accepted or an incident moving on.
- **Compliance → Catalogs, Applicability, Mapping.** The regulation catalogs are the organization's own: you import them (OSCAL or CSV too), edit and publish them. **Applicability** says which applications and scopes each requirement applies to. **Mapping** ties requirements to controls.
- **Controls.** Owner, check frequency (on which the validity of evidence depends) and effectiveness belong to the control. For effectiveness, a **rule** says when to propose "effective" or "at risk": a person confirms the system's proposal.
- **Access review.** Each campaign chooses what to review (roles given to people, group memberships, roles given to groups, external people, or access to applications), the **deadline**, the **reminder frequency** (every 7 days if you leave it), the **default reviewer**, a reviewer per group and what happens to undecided entries at closing: they are kept or revoked. There is no automatic repeat: the cadence (for example every quarter) is the one at which the organization launches campaigns. Whoever manages them holds the **Access manager** role, which you grant under **People and access → Roles**.
- **Who changes these rules.** Changes to the risk matrix, to applicability and to who accepts risks may need another person's approval ([Four eyes](../../quattro-occhi.md), in Italian). You go back to an earlier version as in [Going back to an earlier version](../../torna-versione.md) (in Italian).

Not configurable: the regulations themselves (their texts must be checked against the current ones) and the fact that Regia never sends notifications to the authorities.

## If something looks wrong

- **No notifications after "Classifica".** Probably no scheme is active, or the criteria are not met: read the **Regulatory classification**, which shows which criteria are met.
- **An impacted application is missing.** Link it from the incident with "Application, asset or risk to link".
- **The risk is not in the register.** The stage filter usually shows only open risks: change it if you look for a closed or accepted one.
- **You cannot find the control to link.** Type its code (for example GRC-6) in the field's search. If it does not exist, the compliance officer creates it with **New control**.
- **You cannot change the configuration.** You need the permission "Manage ICT risks and vendors": without it the page is read-only.
- **The notification has fields "to verify" or "missing".** They are inferred by Regia or cannot be taken from the data: complete them before sending.
- **The risk does not pass the threshold.** The attention threshold belongs to the matrix in use: you read and change it in **Configuration**.
- **You cannot see the campaign.** Only the administrator, whoever holds the "Access manager" role, and the auditor see it.

- **BIA cannot be assessed yet.** If the Continuity summary shows a dash for missing business impact analyses (BIAs), map critical functions to [capabilities](09-architettura.md) first. Then return to the summary and check the count.

## Good to know

- **Regia does not send notifications to authorities.** It prepares drafts with filled-in fields and fields to verify. References and templates must be checked against the current text.
- **The compliance officer does not see access review campaigns**: whoever holds the **Access manager** role or the administrator runs them; the auditor reads them.
- **Anyone can report a risk**, without the risk manager role: the report goes to the Risk management group, which takes it on.
- **Whoever asks for an acceptance does not decide it.** To accept a residual risk you request the acceptance and someone else decides.
- **No classification, no deadlines.** While an incident is "Rilevato" no mandatory notification is open.
- **Unlinking a control** is done from the risk with **Unlink**.
- **Assessments can change.** After new facts you can go back to **Assess and treat** and correct likelihood, impact and plan.
- **The organization administrator can do everything**, with a reason recorded in the audit log.
- **Business continuity.** Critical functions have their own impact analysis (BIA) with RTO and RPO, linked to incidents and risks: it has its own guide.

## Learn more

- [Information register and incident notifications](../../registro-notifiche.md) (in Italian): entities, drafts and voluntary notifications.
- [Access review](../../revisione-accessi.md) (in Italian): campaigns on Regia and on applications.
- [Business continuity](../../continuita.md) (in Italian): BIA, RTO, RPO and plans.
- [Risks, compliance and crisis (development)](../../sviluppo/grc.md) (in Italian): API and technical details.
- [Approvals](../../approvazioni.md) and [Four eyes](../../quattro-occhi.md) (in Italian): who decides and who approves changes.

## Next chapter

[Chapter 9: Architecture](09-architettura.md)
