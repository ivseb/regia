# Releases and security: from a critical vulnerability to the release

*Chapter 6 · Video 4:21 (two videos) · for security staff, release managers and anyone who needs to know why a release is on hold*

[![Watch the video: From a critical vulnerability to the fix (2:09)](../video/06-releases-security.en.jpg)](../video/06-releases-security.en.mp4)

[![Watch the video: Planning, certification and metrics (2:12)](../video/06b-releases.en.jpg)](../video/06b-releases.en.mp4)

## In this chapter

- How to see what needs a decision, and how everything that is running is doing, in the Dashboard.
- How a pipeline scan becomes work in Regia, with a due date and an owner.
- How to take on a vulnerability, and why a critical one with a fix stops the release.
- How to request an exception for what cannot be fixed, and who has to approve it.
- How to follow the fix, from the branch to production.
- How to plan a release, see the items it contains and generate its certification.
- How to read the delivery metrics, and which pipelines follow the organisation's policy.

## Before you start

- Regia does not run scans or builds. Your company's pipeline does, and sends the results to Regia (how: [Pipeline CI](../../pipeline-integration.md), in Italian). What you see here starts from that.
- The first part needs someone with the vulnerability permission (the "Security operations" or "DevSecOps lead" role). In the example, Giulia Sala.
- The release part needs the system role "Release manager", granted by whoever administers the organisation. In the example, Irene Fabbri.
- Exceptions are approved by the people named in the exception policy: in the example, Elena Conti and Federica Gatti.
- Each example person has their own login: the video changes person with a caption that says so.
- You need an application in the catalogue with a linked service, and a production release already declared by the pipeline.

## The case

Demo S.p.A. is a bank. It is about to release "App mobile 3.2.0", the app version that brings instant transfers to customers. The release is planned for 12 January 2027, after the year-end freeze.

Transfers go through one service, the instant payments API, in production for twelve days at version 1.4.0. On the day of the release it was clean. But vulnerabilities are discovered even when the code does not change: a few hours ago the pipeline scanned the running version again and found two. The first is critical: the `jsonwebtoken` library 9.0.2 accepts forged tokens, an attack already seen in the wild, and a fix exists, 9.0.3. The second is high, in the TLS library `libssl3` of the base image, and has no fixed version yet.

Giulia Sala, from security, has three things to do: get the critical one fixed by its deadline, explain to the team why the release is on hold, and put a decision in writing for the second. Then Irene Fabbri, the release manager, plans the release with everything it contains and checks how the pipelines behave. A bank's mobile app is at stake: a release with an open critical must not go out, and a decision taken by word of mouth is not enough when an audit arrives.

## What the video shows, step by step

### Part one: from the scan to the fix

1. **Giulia opens DevSecOps → Technical details.** The first page is "Overview": only what needs a decision from someone, most urgent first. The instant payments API is there: updating one library closes a vulnerability, and there is a date to do it by. Nobody typed anything: the data came from the pipeline.

2. **She looks at the Dashboard.** It shows how everything running in production is doing. The numbers are at the top: critical and high vulnerabilities, services released with a blocking check not passed, services not released for a while, installations to scan. Next to them is the comparison with a week ago; below, the trend day by day.

![Production dashboard and weekly changes](../img/06-releases-security.en.jpg)

3. **She presses the number of critical ones.** The table further down keeps only the services behind it. One is `instant-payments-api`. The filter stays in the address, so the same view can be sent to a colleague.

4. **She opens the application page.** Pressing the service name is enough. "What is running now" says, for each environment, the version, since when, with which change and who approved it. Next to it are today's vulnerabilities and those on the day of the release: 1.4.0 was clean, and two came out later.

5. **She moves to Vulnerabilities.** There is one row per thing to do, not one per vulnerability: a single update can close many. The API's row says "jsonwebtoken, 9.0.2 → 9.0.3" and "Used in attacks worldwide".

6. **She searches for the service in the full list.** "Full list" is at the bottom of the page and has the vulnerabilities one by one. In the "Search" field she types `instant-payments-api`: two are left, one critical and one high.

7. **She opens the critical one.** The detail shows the fix ("fix with 9.0.3"), the "Used in attacks worldwide" tag, the likelihood of attack (82%) and the time allowed to fix it, the SLA: 2 days for this critical, 4 for the high one. The days depend on severity and on how much the application matters.

8. **She takes it on.** She presses "Take on". From now on it is hers, and the history records who and when.

9. **She assigns it.** She presses "Assign…", chooses the team "Payments" and the person "Anna Moretti", and confirms with "Assign". Why: Anna will upgrade the library.

10. **She sees why it blocks the release.** She opens the application's "Release gate" tab. The gate is the question the pipeline asks Regia before installing in production. Here the answer is "blocked": a critical with an available fix is open. Giulia shows it to the team, so they know what to do to unblock.

11. **She moves to the one without a fix.** Back in the list she opens the high one on `libssl3`. It has no fixed version: waiting is not a plan, a written decision is needed.

12. **She requests the exception.** She presses "Request exception", writes the reason (no fixed version of the TLS library exists; transfers go through the gateway, which does not expose it), sets "Valid until" to a date 45 days away and presses "Request approval". There is always an end date, and it cannot exceed the maximum set by the policy.

13. **She sees who has to approve it.** She opens "Decisions and exceptions": the request is "pending approval", with the name of who decides first, Elena Conti.

14. **Elena approves.** Now as Elena Conti, the architect: the request is in her To do. She presses "Approve", writes a note ("the gateway does not expose the library, review at expiry") and sends it with "Send". The step passes to Federica Gatti, the risk manager.

15. **Federica signs and the exception comes into force.** This happens off camera. Once both have signed, in "Decisions and exceptions" the exception shows as "in force" until the chosen date.

16. **The fix is in a branch.** Anna makes the upgrade in a branch of the code and opens a pull request. On the application page, under "Branches and changes", you read that the branch closes one vulnerability compared with the main one, that the pipeline passed and that the trial version, 1.4.1-rc.1, already runs in staging.

17. **1.4.1 goes to production.** The branch is merged and the pipeline reports the new version, with a new scan. In "What is running now" production is at 1.4.1 with nothing serious left: the critical one is fixed, the high one is covered by the exception.

18. **The critical closes by itself.** In the full list, under "Closed and resolved", Giulia searches for the vulnerability: it shows "closed automatically", because the scan no longer finds it. Nobody had to remember to close it.

19. **Configuration.** The last caption is a reminder: deadlines and who approves exceptions are this organisation's own, and you change them in Configuration → Vulnerability rules.

### Part two: the release, its certification and the metrics

20. **Irene opens Releases from the menu.** She can see deliveries reported by pipelines and open plans.

21. **She reads where a release stands.** Prepared, approved and installed are three different moments. Below are the version it starts from and the one it moves to, the serious vulnerabilities and the evidence; next to them, "What is missing".

22. **She plans version 3.2.0 of the mobile app.** She enters `3.2.0` in **Name or version**, sets the date after the year-end freeze and selects the application and request. A single change can cover several releases.

23. **She checks the plan.** Here the change uses the request key. Agree on the application, environment and technical version with the team before delivery. You can edit the display name in the details.

24. **She adds two stories to the scope.** Compare planned items with work progress. A completed story may still be missing from the package. Check declared contents on delivery. Without a manifest, a key in a commit is only a clue.

25. **She reads the release notes.** A plan shows a preview. After delivery, check items marked **Reported by pipeline** or **Manually confirmed**. Items marked **Commit to check** stay out of the notes until confirmed.

26. **She opens the certification.** From the link on the release page. The certification gathers items, tests, checks and gate decisions in one document, for whoever approves the change.

27. **She generates it.** She presses "Generate certification". If items are missing, or the change has no request, Regia asks for confirmation with "Generate anyway". The generated version stays as it is, with its fingerprint and the name of who generated it; the verdict also says what is missing (here, the test results).

28. **She searches for 3.2.0 in Planning.** Compare the plan with the delivery. A manager can freeze the scope as a baseline. Later changes require management permissions and a reason.

![Version search in Planning](../img/06b-releases.en.jpg)

29. **She follows a component’s UAT link.** Check the application, version and change in the [test cycles](07-test.md) before attributing results to a release. Then return to delivery metrics for frequency, lead times and failures.

30. **She sees who follows the policy.** In Configuration → DevSecOps → Policy, the "Who follows it" tab: which checks every pipeline should run (tests, quality, secrets, dependencies, static analysis, image) and which it really runs. Today's gaps become tomorrow's gate blocks.

31. **Configuration.** The closing caption says it here too: gate rules, release settings and the policy are this organisation's own.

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

- **Fix times (SLA).** In Configuration → Vulnerability rules, the "Deadlines" tab: days by severity and by application criticality, the notice period, automatic assignment to the owning team and escalations (who is told before and after the deadline). Before saving you see how many of today's vulnerabilities would be overdue.
- **How strict to be.** In the same tab three ready-made levels (Cautious, Balanced, Basic) fill in the rules. You can require a second person to say that a serious problem does not count, and a shorter time for problems already used in attacks. See [Security at a glance](../../security-posture.md) (in Italian).
- **Exceptions.** In the "Exceptions" tab of the same page: the maximum duration, and who approves depending on the risk level, with one or more steps in sequence. In the example one rule calls for Elena Conti and then Federica Gatti.
- **Fixes, CI actions and Renovate.** In the other tabs: how fixes are prepared, which actions Regia may start in CI (outside production only, approved by security) and the policy for automatic dependency updates. See [Prepare vulnerabilities](../../vulnerability-prep.md) (in Italian).
- **Gate and branch rules.** In Configuration → Release gate: for each environment the mode (block, warn, off) and the rules (vulnerabilities, code findings, pipeline checks, approved change, release window, requirements, free conditions); and who may approve an override. Branches and environments are described in "Prepare → Environments and branches".
- **DevSecOps policy.** In Configuration → DevSecOps → Policy: which checks every pipeline must run; the "Who follows it" tab says who really runs them. In Configuration → DevSecOps also the certification sections and the closing keywords.
- **Integrations.** GitHub, GitLab and Gitea to read repositories and pipelines; Sonar for code quality; ServiceNow for changes and incidents; ALM for tests: [GitHub](../../devsecops-github.md), [GitLab](../../devsecops-gitlab.md), [Gitea](../../devsecops-gitea.md), [Sonar](../../devsecops-sonar.md), [ServiceNow](../../devsecops-servicenow.md), [ALM](../../devsecops-alm.md) (all in Italian).
- **Who configures.** The "Configure DevSecOps" permission (the "DevSecOps lead" role) lets someone change times, gate and policy without being an administrator: [Configuration owners](../../config-owners.md) (in Italian).

To include change data in the minutes, see [Insert release note](10-documents.md). A certification identifies the version reviewed. For a [Deployment phase](04-projects.md) decision, check the project gate as well.

## Good to know

- Where do you see whether something you asked for was fixed? In **DevSecOps → Actions**, and on the application's page under “What was asked”. The next check closes it, not whoever fixed it.
- To see all applications together use **DevSecOps → Map**: where they can be reached from, what to update, how they are doing in every environment. **DevSecOps → Applications** lists the same ones by due date.
- Whoever answers for security can start from **DevSecOps → Security at a glance**: one line for each thing to know or decide, with a report to print. Whoever answers for an application finds their list in **My applications**.
- Regia runs no scans: if the pipeline sends nothing, there is nothing to see. "Never scanned" does not mean "clean".
- The numbers refer to the last scan received, and the page shows its date. To see new vulnerabilities right away, have the pipeline scan the installed versions every day.
- Vulnerabilities with an exception in force are not counted among those to deal with, either in the Dashboard or on the application page. They come back when it expires.
- A vulnerability closes by itself only when a later scan no longer finds it. Otherwise it is marked resolved by hand.
- Closing a critical or declaring a false positive is reserved for security; the team can take on and assign.
- An exception always has an end date and goes through approval: it does not change the vulnerability's data, it goes alongside it.
- The gate blocks only if the environment is in "block" mode; at the start "warn" is better. A block is overcome with a justified override, approved by someone other than the requester.
- Planning a release does not make it go out: it describes it. Only a release manager can cancel it, with a reason.
- A generated certification cannot be edited: if the data changes, generate a new version.
- The organisation administrator can do everything, always "ex officio" with the reason recorded.

If you see **Architecture of the request or change**, open the [linked view](09-architecture.md) and compare dependencies with the release scope. A proposed shape may still be awaiting confirmation. Check the version actually tested in the test cycle.

## If something is wrong

- **I cannot see the vulnerability I expect.** Check that the service is linked to an application (Configuration → DevSecOps) and that the pipeline sent the scan of the version that runs in production.
- **The buttons are grey.** You lack a permission: the page says which role is needed and who can grant it.
- **The gate blocks for other reasons.** The gate evaluates all the environment's rules: open the reasons one by one, each has its own link.
- **The exception is stuck.** Look in "Decisions and exceptions" at who still has to sign: whoever administers the approval path can reassign the stuck step, with a reason.

## Try it yourself

After the video, repeat the path on your own data.

1. Open DevSecOps → Technical details → Dashboard and press the number of critical vulnerabilities, then the name of a service: read what is running and what came out after the release.
2. In Vulnerabilities → Full list, search for that service. Take on the vulnerability closest to its deadline and assign it to the team that must fix it.
3. Open the application's "Release gate" tab and read the reasons for the production environment.
4. If a vulnerability has no fix, request an exception with a reason and an end date.
5. In **Releases → Planning**, find the version, add the stories and check which ones are included.
6. Generate the certification when the items and the request are the right ones.

## Learn more

- [DevSecOps: the panels](../../devsecops.md) (in Italian)
- [Vulnerabilities: from triage to release](../../vulnerabilities.md) (in Italian)
- [Prepare vulnerabilities](../../vulnerability-prep.md) (in Italian)
- [Releases, release notes and certification](../../releases.md) (in Italian)
- [CI pipelines](../../pipeline-integration.md) (in Italian)
- [DevSecOps API for pipelines](../../devsecops-api.md) (in Italian)
- [Approvals](../../approvals.md) (in Italian)
- [Configuration owners](../../config-owners.md) (in Italian)

## Next chapter

[Chapter 7: Testing](07-test.md)
