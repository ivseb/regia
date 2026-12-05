# Risks, incidents and compliance

*Chapter 8 · 12 minutes · for incident, risk and compliance teams*

[![Watch the video: Risks, incidents and compliance (3 min)](../video/08-rischi-conformita.en.jpg)](../video/08-rischi-conformita.en.mp4)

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
- Regulatory regimes such as **DORA** and **NIS2** are switched on in the configuration (**Risks and incidents → Configuration**). In the sample organization DORA is active, which is what you see in the video. If a regime is off, classification creates no mandatory notifications.
- For the access review you need a closed campaign: whoever manages it creates it under **Configuration → People and access**.

## The incident

1. Open **Risks and incidents** and the **Incidents** tab. Notifications due appear at the top, the list of incidents below. For a new one press **Report an incident**: say what is happening, when it was detected, add a description and pick the impacted applications.
2. Open the incident. Its stage is "Rilevato" (detected): no classification, no deadline.
3. In the **Details** tab read **Impact and criteria**: duration and downtime, clients affected, data loss, economic impact, reputation. These are the figures the regulations use to decide whether an incident is serious. At the bottom are the **Impacted applications and services**.
4. Press **Classifica** (Classify). Regia applies the regimes that are on and shows under **Regulatory classification** which criteria are met. Here DORA says "major" and NIS2 "significant".
5. Under **Regulatory notifications** each notification appears with its deadline. The clock starts at detection, not at classification. Later notifications wait for the previous stage.
6. Press **Open the crisis view** to get the clock, the impact on applications, decisions and the notification draft on one screen, which works well on a phone too. Regia prepares the draft but sends nothing: you send it.
7. After classification the incident moves on through its stages: **Prendi in carico** (take charge), **Segna come risolto** (mark as resolved), then the post-incident review (postmortem) and closure. The **Details** tab holds the timeline, the postmortem and the corrective actions.
8. When an incident reveals a structural weakness, as here with one provider carrying everything, a risk is born. That is the next step.

## The risk

1. Federica opens the **Risks** tab and presses **New ICT risk**.
2. She writes the **Risk** (the title) and the **Description**. She picks the **Inherent likelihood** and **Inherent impact**: the risk before any control. Here 4 by 4, which is 16 out of 25.
3. She picks the **Exposed application**, the payments module, and presses **Create risk**. The register ranks it above the attention threshold.
4. She opens the risk and, in the **Details** tab, **Assess and treat**. She enters the **residual** likelihood and impact (what is left once the controls work) and the **Treatment**: mitigate, transfer, avoid or accept. To mitigate she writes the **Treatment plan** and a treatment due date. Then **Save**.
5. In **Exposed to the risk**, the field "Application, asset, supplier or control to link" ties the control that treats the risk. You see it under **Treatment controls**; **Unlink** removes it.

## Who decides what

- **Stefano** decides the classification and which notifications to prepare.
- **Federica** decides how to treat the risk and proposes acceptance of what is left.
- **Laura** decides which controls support the regulations and which evidence is missing.
- **Franco** does not decide: he reads, and can follow every result to its evidence.
- The **risk owner** is a named person: the risk has someone who answers for the deadline.

## The control and the access review

1. Laura opens **Compliance** and the **Controls** tab. Each control shows owner, frequency, effectiveness, regulations, valid evidence and uncovered requirements.
2. She opens the control for business continuity of critical functions: in its **Compliance** tab she sees the owner, the frequency and the evidence that supports it.
3. Franco, the auditor, opens **Configuration → People and access → Access review**. The list of campaigns shows status and progress.
4. He opens the "Q4 access review": every item was confirmed or revoked. On closing, the outcome became compliance evidence, and its code, for example EVI-12, is a link.

## If something looks wrong

- **No notifications after "Classifica".** Probably no regime is on, or the criteria are not met: read the **Regulatory classification**, which shows which criteria are met.
- **An impacted application is missing.** Link it from the incident with "Application, asset or risk to link": the list comes from the catalogue.
- **The risk is not in the register.** The stage filter usually shows only open risks: change it if you look for a closed or accepted one.
- **You cannot find the control to link.** Type its code (for example GRC-6) in the field's search. If it does not exist, the compliance officer creates it with **New control**.
- **You cannot see the campaign.** Only the administrator, whoever holds the "Responsabile degli accessi" (access manager) role, and the auditor see it.

## Good to know

- **Whoever asks for an acceptance does not decide it.** To accept a residual risk you request the acceptance and someone else decides in the **Approvals** tab.
- **Regia does not send notifications to authorities.** It prepares drafts with filled-in fields and fields to verify. References and templates must be checked against the current text.
- **The compliance officer does not see access review campaigns**: whoever holds the **Responsabile degli accessi** (access manager) role or the administrator runs them; the auditor reads them.
- **No classification, no deadlines.** While an incident is "Rilevato" no mandatory notification is open.
- **Anyone can report a risk**, without the risk manager role: the report goes to the Risk management group, which takes it on.
- **Assessments can change.** After new facts you can go back to **Assess and treat** and correct likelihood, impact and plan.
- **The organization administrator can do everything**, with a reason recorded in the audit log.
- **Business continuity.** Critical functions have their own impact analysis (BIA) with RTO and RPO, linked to incidents and risks: it has its own guide.

## Learn more

- [Information register and incident notifications](../../registro-notifiche.md) (in Italian): entities, drafts and voluntary notifications.
- [Access review](../../revisione-accessi.md) (in Italian): campaigns on Regia and on applications.
- [Business continuity](../../continuita.md) (in Italian): BIA, RTO, RPO and plans.
- [Risks, compliance and crisis (development)](../../sviluppo/grc.md) (in Italian): API and technical details.

## Next chapter

[Chapter 9: Architecture](09-architettura.md)
