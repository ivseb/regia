# Releases and security: from a critical vulnerability to the release

*Chapter 6 · 4 minutes (two videos) · for security staff, release managers and anyone who needs to know why a release is on hold*

[![Watch the video: From a critical vulnerability to the fix (2 min)](../video/06-rilasci-sicurezza.en.jpg)](../video/06-rilasci-sicurezza.en.mp4)

[![Watch the video: Planning, certification, adherence and metrics (2 min)](../video/06b-rilasci.en.jpg)](../video/06b-rilasci.en.mp4)

> **The videos predate the five panels.** The path is the same, only the starting point changes. The searchable list, with "To fix" and "Closed and resolved", opens from the bottom of the **Vulnerabilities** page with "Full list"; exceptions with "Decisions and exceptions". Pipeline adherence is in Configuration → DevSecOps → Policy, in the tab that shows who follows it. Delivery metrics open from the bottom of **Releases and certifications**. The new pages: [the five DevSecOps panels](../../devsecops.md) (in Italian).

## In this chapter

- How a pipeline scan becomes work in Regia, with a due date and an owner.
- How to take on a vulnerability, and why a critical one with a fix stops the release.
- How to request an exception for what cannot be fixed, and who has to approve it.
- How to plan a release, see the items it contains and generate its certification.
- How to read pipeline adherence and delivery metrics.

## Before you start

- Regia does not run scans or builds. Your company's pipeline does, and sends the results to Regia (how: [Pipeline CI](../../integrazione-pipeline.md), in Italian). What you see here starts from that.
- The first part needs someone with the vulnerability permission (the "Security operations" or "DevSecOps lead" role). In the example, Giulia Sala.
- The release part needs the system role "Release manager", granted by whoever administers the organisation. In the example, Irene Fabbri.
- Exceptions are approved by the people named in the exception policy: in the example, Elena Conti and Federica Gatti.
- Each example person has their own login: the video changes person with a caption that says so.
- You need an application in the catalogue with a linked service, and a production release already declared by the pipeline.

## The case

Demo S.p.A. is a bank. It is about to release "App mobile 3.2.0", the app version that brings instant transfers to customers. The release is planned for 12 January 2027, after the year-end freeze.

Transfers go through one service, the instant payments API, already in production at version 1.4.0. On Friday the pipeline scans it and sends Regia two findings. The first is critical: the `jsonwebtoken` library 9.0.2 accepts forged tokens, an attack already seen in the wild, and a fix exists, 9.0.3. The second is high, in the TLS library `libssl3` of the base image, and has no fixed version yet.

Giulia Sala, from security, has three things to do: get the critical one fixed by its deadline, explain to the team why the release is on hold, and put a decision in writing for the second. Then Irene Fabbri, the release manager, plans the release with everything it contains and checks how the pipelines behave. A bank's mobile app is at stake: a release with an open critical must not go out, and a decision taken by word of mouth is not enough when an audit arrives.

## What the video shows, step by step

### Part one: from the scan to the fix

1. **Giulia opens DevSecOps → Vulnerabilities.** She uses the left menu, then the "Vulnerabilities" tab at the top. Why: what pipelines find in the production versions becomes work here, with a due date, a team and a path to the fix. Nobody typed anything: the two findings came from the scan.

2. **She searches for the service.** In the "Search" field she types `instant-payments-api`. The list and the dashboard now show that service only: two findings, one critical and one high.

3. **She reads the dashboard.** At the top: what is to fix, past due, expiring in the next seven days, exceptions in force and actually exploited. It tells her what to do first.

4. **She opens the critical one.** She clicks the vulnerability. The detail shows the fix ("fix with 9.0.3"), the "Actually exploited" tag with its likelihood of attack (82%) and the fix deadline, the SLA: 2 days for this critical, 4 for the high one. The deadline comes from the SLA policy, which depends on severity and on the application's criticality.

5. **She takes it on.** She presses "Take on". From now on it is hers, and the history records who and when.

6. **She assigns it.** She presses "Assign…", chooses the team "Payments" and the person "Anna Moretti", and confirms with "Assign". Why: Anna, in that team, will upgrade the library. The vulnerability moves to "taken on" with her name.

7. **She sees why it blocks the release.** She opens the application's "Release gate" tab. The gate is the question the pipeline asks Regia before deploying to production. Here the answer is "blocked": the vulnerability rule is not met, because a critical with an available fix is open. Giulia shows it to the team, so they know what to do to unblock.

8. **She moves to the one without a fix.** Back in Vulnerabilities she opens the high one on `libssl3`. It has no fixed version: waiting is not a plan, a written decision is needed.

9. **She requests the exception.** She presses "Request exception", writes the reason (no fixed version of the TLS library exists; transfers go through the gateway, which does not expose it), sets "Valid until" to a date 45 days away and presses "Request approval". There is always an end date, and it cannot exceed the maximum set by the policy.

10. **She sees who has to approve it.** She opens the "Decisions" tab: the request shows as "pending approval" with the name of who must decide, first Elena Conti.

11. **Elena approves.** Now as Elena Conti, the architect: the request is in her To do. She presses "Approve", writes a note ("the gateway does not expose the library, review at expiry") and sends it with "Send". The step passes to Federica Gatti, the risk manager.

12. **Federica signs and the exception comes into force.** This happens off camera. Once both have signed, in "Decisions" the exception shows as "in force" until the chosen date; the vulnerability leaves "To fix" and moves to "Under exception".

13. **The fix arrives.** Anna ships the upgrade: the pipeline declares version 1.4.1 in production and sends a new scan, without the critical.

14. **The critical closes by itself.** In "Closed and resolved" Giulia searches for the vulnerability: it shows "closed automatically", because the scan no longer finds it. Nobody had to remember to close it.

### Part two: the release, adherence and metrics

15. **Irene opens Releases.** From DevSecOps, the "Releases" tab. It lists the releases declared by pipelines and those planned by hand.

16. **She plans "App mobile 3.2.0".** She presses "Plan a release" and fills in the form: name "App mobile 3.2.0", planned date 12 January 2027, application "App mobile clienti" and the request "Instant transfers in the mobile app". Why: to tie the code that goes out to the business need that asked for it. She presses "Plan".

17. **The release exists.** The page shows "(planned)", the date, who planned it and the change, which is the request's key. When the pipeline declares the same version, the release attaches to this one.

18. **She adds the items.** A release's items come from commits that mention their key. For those that did not, Irene presses "Add items", searches for the story "Confirm instant transfers with fingerprint", writes the reason ("The commit did not mention the key") and presses "Add". She does the same with "Receipt of instant transfers in the app". Each item keeps who added it, when and why.

19. **She reads the release notes.** Below the items, the notes are built from them: what goes out, in words that people who talk to customers can read. They can be copied or downloaded as Markdown.

20. **She opens the certification.** From the link on the release page. The certification gathers items, tests, checks and gate decisions in one document, for whoever approves the change.

21. **She generates it.** She presses "Generate certification". If items are missing, or the change has no request, Regia asks for confirmation with "Generate anyway". The generated version stays as it is, with its fingerprint and the name of who generated it; the verdict also says what is missing (here, the test results).

22. **She looks at pipeline adherence.** In DevSecOps → "Pipeline adherence": which checks every pipeline should run (tests, quality, secrets, dependencies, static analysis, image) and which it really runs. Today's gaps become tomorrow's gate blocks.

23. **She looks at delivery metrics.** In "Delivery metrics": the four DORA measures (deployment frequency, lead time for changes, change failure rate, time to restore), computed from releases, checks and incidents already in Regia. Each number explains what it counted and what is missing when it cannot be computed.

24. **Configuration.** The closing caption says it: deadlines, approvers and gate rules are this organisation's own and you change them in Configuration.

### Who does what in the example

| Person | Role | What they do |
|---|---|---|
| Giulia Sala | Security | Takes on, assigns, requests the exception, follows the closure |
| Anna Moretti | Developer, Payments team | Upgrades the library and ships version 1.4.1 |
| Elena Conti | Architect | First signature on the exception |
| Federica Gatti | Risk manager | Second signature on the exception |
| Irene Fabbri | Release manager | Plans "App mobile 3.2.0", adds items, generates the certification |
| Paolo Riva | Team lead | Could receive the vulnerability instead of Anna: the choice of person is free |

## You can configure this

The process shown is the one in the example. In Regia the organisation adapts it to itself, without changing code. For this topic you can change:

- **Fix times (SLA).** In Configuration → Vulnerabilities, the "Deadlines" tab: days by severity and by application criticality, the notice period, automatic assignment to the owning team and escalations (who is told before and after the deadline). Before saving you see how many of today's vulnerabilities would be overdue.
- **Exceptions.** In the "Exceptions" tab of the same page: the maximum duration, and who approves depending on the risk level, with one or more steps in sequence. In the example one rule calls for Elena Conti and then Federica Gatti.
- **Fixes, CI actions and Renovate.** In the other tabs: how fixes are prepared, which actions Regia may start in CI (outside production only, approved by security) and the policy for automatic dependency updates. See [Prepare vulnerabilities](../../prepara-vulnerabilita.md) (in Italian).
- **Gate and branch rules.** In Configuration → Release gate: for each environment the mode (block, warn, off) and the rules (vulnerabilities, pipeline checks, approved change, release window, requirements, free conditions); and who may approve an override. Branches and environments are described in "Prepare → Environments and branches".
- **DevSecOps policy.** In Configuration → DevSecOps → Policy: which checks every pipeline must run (the basis of adherence); in Configuration → DevSecOps also the certification sections and the closing keywords.
- **Integrations.** GitHub, GitLab and Gitea to read repositories and pipelines; Sonar for code quality; ServiceNow for changes and incidents; ALM for tests: [GitHub](../../devsecops-github.md), [GitLab](../../devsecops-gitlab.md), [Gitea](../../devsecops-gitea.md), [Sonar](../../devsecops-sonar.md), [ServiceNow](../../devsecops-servicenow.md), [ALM](../../devsecops-alm.md) (all in Italian).
- **Who configures.** The "Configure DevSecOps" permission (the "DevSecOps lead" role) lets someone change times, gate and policy without being an administrator: [Configuration owners](../../responsabili-configurazione.md) (in Italian).

## Good to know

- Regia runs no scans: if the pipeline sends nothing, there is nothing to see. "Never scanned" does not mean "clean".
- A vulnerability closes by itself only when a later scan no longer finds it. Otherwise it is marked resolved by hand.
- Closing a critical or declaring a false positive is reserved for security; the team can take on and assign.
- An exception always has an end date and goes through approval: it does not change the vulnerability's data, it goes alongside it.
- The gate blocks only if the environment is in "block" mode; at the start "warn" is better. A block is overcome with a justified override, approved by someone other than the requester.
- Planning a release does not make it go out: it describes it. Only a release manager can cancel it, with a reason.
- A generated certification cannot be edited: if the data changes, generate a new version.
- The organisation administrator can do everything, always "ex officio" with the reason recorded.

## If something is wrong

- **I cannot see the vulnerability I expect.** Check that the service is linked to an application (Configuration → DevSecOps) and that the pipeline sent the scan of the version that runs in production.
- **The buttons are grey.** You lack a permission: the page says which role is needed and who can grant it.
- **The gate blocks for other reasons.** The gate evaluates all the environment's rules: open the reasons one by one, each has its own link.
- **The exception is stuck.** Look in "Decisions" at who still has to sign: whoever administers the approval path can reassign the stuck step, with a reason.

## Try it yourself

After the video, repeat the path on your own data.

1. Open DevSecOps → Vulnerabilities and search for the name of one of your services.
2. Take on the vulnerability closest to its deadline and assign it to the team that must fix it.
3. Open the application's "Release gate" tab and read the reasons for the production environment.
4. If a vulnerability has no fix, request an exception with a reason and an end date.
5. In Releases, plan the next release and add the items that commits do not mention.
6. Generate the certification when the items and the request are the right ones.

## Learn more

- [Vulnerabilities: from triage to release](../../vulnerabilita.md) (in Italian)
- [Prepare vulnerabilities](../../prepara-vulnerabilita.md) (in Italian)
- [Releases, release notes and certification](../../rilasci.md) (in Italian)
- [CI pipelines](../../integrazione-pipeline.md) (in Italian)
- [DevSecOps API for pipelines](../../devsecops-api.md) (in Italian)
- [Approvals](../../approvazioni.md) (in Italian)
- [Configuration owners](../../responsabili-configurazione.md) (in Italian)

## Next chapter

[Chapter 7: Testing](07-test.md)
