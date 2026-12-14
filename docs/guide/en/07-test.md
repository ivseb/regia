# Testing: cases, plans and runs

*Chapter 7 · Video 2:06 · for testers and test leads*

[![Watch the video: Testing, cases, plans and runs (2:06)](../video/07-test.en.jpg)](../video/07-test.en.mp4)

Demo S.p.A. is a bank. The release "Mobile app 3.2.0" brings instant payments to the customer app. Before it ships, the test team has to prove that payments work, and that they stop in the right way when a customer goes over the daily limit. In this chapter you follow that acceptance test, from a written test case to an open bug.

## In this chapter

- Write a test case with its steps.
- Plan a test cycle for a version.
- Run a case step by step and record the result.
- Open a bug from a failed step.
- Find the result again in the release certification.

## Before you start

- The **Test management** module must be on (**Configuration → Modules**). The menu then shows **Tests**.
- To write cases, folders and cycles you need the **Test manager** role. To run tests you need the **Tester** role. Without them you can only look, and the page tells you who can grant the roles.
- Organization administrators can do everything: the video uses that access.
- The workspace of the application (here "App mobile") and the application in the catalogue (here "App mobile clienti") must exist.

## The case

Demo S.p.A. is about to release "Mobile app 3.2.0", which brings instant payments to customers. Acceptance runs in the "acceptance" environment, under the change number the bank uses to authorise the release. If payments fail, or do not stop the way they should, customers' money and the bank's reputation are at risk.

The folder "Instant payments · Mobile app 3.2.0" already holds two cases: "Instant transfer under the daily limit" (test amount EUR 1,200.00) and "Transfer over the limit: refusal with a clear message" (EUR 60,000.00, against a daily limit of EUR 50,000). A colleague has already run the first and it passed. The second still has to be tried. One scenario is missing: the beneficiary's bank does not answer.

In the chapter the test team writes the third case, opens the cycle "Instant payments acceptance" (version 3.2.0), runs the limit case and finds that the app shows "Technical error 500" instead of the expected message. They open the bug, and the result appears in the release certification.

## What the video shows, step by step

One person acts in the video, with administrator access, which counts as both Test manager and Tester. In a real organization the two parts belong to different people.

### Write the cases

1. **Open "Tests" in the menu.** The **Test plan** opens with the "App mobile" workspace chosen at the top. There is no "New plan" button: the plan is the **folders** on the left, and the team keeps one for each release. *Why:* whoever looks finds at once what has to be tried for that version.
2. **Choose the folder "Instant payments · Mobile app 3.2.0".** On the right are the two cases already written, each with its key (for example TC-12), number of steps, how many items it verifies and its last result. *Why:* you look at what exists before writing, to avoid duplicates.
3. **Press "New case" and type the title "Beneficiary not reachable".** The folder you were in is already suggested. *Why:* a case is a scenario you can repeat identically at every release.
4. **Press "Create and write the steps".** The case is born as "Draft" and opens on the **Steps** tab.
5. **Write the precondition, the action and the expected result.** Precondition: "The beneficiary's bank is switched off in the test environment". Action: "Send an instant transfer to that bank". Expected result: "The app says the beneficiary is not reachable". The **Data** field, not used here, is for exact values such as an amount. *Why:* whoever runs the case must know where to start and what to see, without interpreting.
6. **Press "Add a step" and "Save the steps".** Second step: "Check the balance", expecting "No money has left the account". Saving creates a new version. *Why:* old versions stay and each run remembers which one it used, so a result never changes meaning if the case is rewritten. If a colleague saves while you type, Regia tells you instead of overwriting.

### Plan the cycle

7. **Open the [release](06-rilasci-sicurezza.md) and choose “Review UAT · 3.2.0”.** The link filters acceptance cycles for that component. When starting from **Test → Cycles**, check the same filters.
8. **Open the cycle.** Verify the application, version, environment and change number. A signature for 3.1.0 does not cover 3.2.0 under the same change. For another version, create a cycle and reuse the plan.
9. **Press "Plan cases".** Choose the "App mobile" space, **All the cases of a folder**, the release folder and **Add to the cycle**. Regia includes subfolders and skips obsolete cases and cases already in the cycle: the colleague's case stays as it is, with its result. The **Planned cases** are now three.

### Run the case and open the bug

**Check revisions before running.** Expand **Current case states**. If the case is a draft or has changed, compare its steps with the behaviour expected for this version. Ask for the review required by your team. Each run keeps the steps it used even after the case changes.

![Revisions of the cases planned for acceptance testing](../img/07-test.en.jpg)

10. **Press "Run" on the over-the-limit case.** The run copies the steps of the current version and shows them one at a time.
11. **Mark the first step "Passed".** The transfer form opens as expected. For each step the results are **Passed**, **Failed**, **Blocked** and **N/A**.
12. **Mark the second step "Failed".** With EUR 60,000.00 the app does not show "Daily limit of EUR 50,000 exceeded" but a generic error. In **Actual result** write "The app says «Technical error 500»". *Why:* the field appears only for a failed or blocked step and tells the developer what really happened, next to what was expected.
13. **Press "Create the bug from this step", check it and press "Create the bug".** Regia writes the description: case, cycle, version, environment, change, step, data, expected and actual result. *What changes:* a bug is born, linked to the case that found it, to the cycle and to the change, and reaches the developers with everything needed to reproduce it.
14. **Mark the third step "Passed" and press "Finish".** No money left the account. The result is worked out from the steps: one failed step is enough to fail the case, so here the case is "failed". The result goes on the planned case.

### Find the result again

15. **Go back to the cycle.** One case passed, one failed (with its open bug) and one is still to run: the new "Beneficiary not reachable". At the bottom **Defects found** lists the bug.
16. **Open the change number.** In the cycle it is a link and leads to the **Release certification**.
17. **Read the certification.** It gathers the cycle's results and the open defect, next to the release and the other checks, ready to paste into the change. *Why:* whoever approves reads the findings, such as a failed test or an open serious defect, before deciding.
18. **The video's last caption:** roles, case types and gate rules are this organisation's own and are changed in Configuration. See the next section.

## Who does what, in short

- The **Test manager** writes cases and folders, creates cycles and plans cases.
- The **Tester** runs the cases and records the result of each step.
- Developers receive the **bug** opened from the failed step, with all the data to reproduce it.
- Whoever approves the change reads the result in the **release certification**.
- The same people can hold several roles: in small teams the author of a case also runs it.

## What changes next, in brief

| Step | What is created or updated | Who sees it |
|---|---|---|
| New case saved | A "Draft" case with version 1 of the steps | The test plan, the release folder |
| Plan cases | Three rows in the cycle's **Planned cases** | The tester, who finds the cases to run |
| Failed step | The **Actual result** field and the option to open a bug | Whoever runs the case |
| Create the bug | A bug linked to case, cycle and change | Developers; **Defects found** in the cycle |
| Finish | The case result: failed | The cycle, the certification, the gate |
| Change number | The cycle's row in the certification | Whoever approves the change |

## You can configure this

The acceptance test shown is **the example's own**. In Regia the roles, the case process, the fields and the gate rules belong to the organization and are changed under **Configuration**, with no technical help.

- **The module.** **Configuration → Modules → Test management** switches it on and off. Switching it on prepares the "Test case" type, its process and the two roles.
- **The test tool.** In **Configuration → Test management** you choose which results count for the certification, the gate and the evidence: **Regia**, **ALM/Quality Center** or **Both** (the default). An application can use a different tool from the organization, to move from ALM to Regia one application at a time. The same page sets the space where the automated cases sent by the pipeline (JUnit) are born.
- **Who writes and who runs.** **Test manager** writes cases, folders and cycles, runs and configures. **Tester** runs. Roles are given to people or groups in **Configuration → People and access → Roles**, where you can also create **custom roles** with the permissions "Write test cases", "Run tests" and "Configure test management".
- **The case process.** A case is an element with a starting process (Draft, In review, Ready, plus Obsolete). Under **Processes** you change phases, transitions, who advances them and the automations ([Automations](../../automazioni.md), in Italian). Who looks after processes without being an administrator is set in **People and access → Owners** ([Configuration owners](../../responsabili-configurazione.md), in Italian).
- **The fields.** Under **Configuration → Fields** you add custom fields to cases, as to any element. Action, expected result and data of the steps, and the preconditions, are fixed. Manual or automated is chosen case by case.
- **The gate rules.** Under **Configuration → Release gates** the rule **Change tests** reads the results of the cycles. You set:
  - **failed tests allowed** and **blocked tests allowed**;
  - **tests executed at least (%)**, counted on the total without the not-applicable ones;
  - the **defect severity** that counts and the **open defects allowed** (a Blocker bug weighs as critical, High as high, Normal as medium, Low as low);
  - **results required**: with no results the gate does not pass.
- **The starting values** are: no failed tests, 100% executed, no open defect of high or critical severity, results required. With these, the failed case in the video would fail the gate.
- **Warn, Block, Off.** For each environment the gate policy is one of these three, and each rule has its own level. Who approves gate overrides (waivers) is chosen in **Configuration → Who approves**.
- **Approving changes.** Someone who changes gate rules without being an organization administrator sees the change take effect only after another person approves it ([Four eyes](../../quattro-occhi.md), in Italian). You go back to an earlier version as described in [Going back to an earlier version](../../torna-versione.md) (in Italian).
- **AI.** If it is on and the function "Test cases from the story" has a model in **Configuration → Artificial intelligence**, stories show **Propose test cases**.

Not configurable: how a case result is worked out (one failed step fails the case) and the list of results a step can have.

## If something looks wrong

- **You do not see Tests in the menu.** The module is off: an administrator switches it on in **Configuration → Modules**.
- **New case or Run is missing.** You do not have the right role. The page says which one is needed and who can grant it.
- **You cannot find the cycle.** Search by change number.
- **The case does not show up in the cycle.** Check that it is in the folder you chose and not obsolete.
- **A step does not keep its result.** The **Actual result** field is saved when you leave it: press the result button again if needed.
- **You wrote steps while a colleague changed them.** Regia does not overwrite: it warns you that the steps have changed.
- **The percentage run is lower than expected.** Not-applicable cases do not count in the total, cases still to run do.
- **You cannot find the certification.** Open the change number from the cycle page: it is a link.
- **You made a mistake in a run.** **Cancel the run** deletes it, as long as it has not opened bugs.

## Good to know

- **Who can do what.** Writing cases and cycles belongs to the Test manager, running belongs to the Tester. Without the role you see the status and who can grant it.
- **One change, many cycles.** A change can have several Regia cycles and test sets read from ALM: they add up in the certification.
- **Step versions.** On the Steps tab the versions button (for example "Show the 2 versions") opens the earlier versions; a run stays tied to the version it used.
- **Where a case's results live.** On the case page the **Runs** section lists every run, in every cycle, with result, version, environment and who ran it.
- **A failed case is not fixed by hand.** After the fix, run the case again: the new result goes on the planned case and is the one the certification and the gate count.
- **A case with runs** cannot be removed from the cycle: mark it not applicable instead.
- **Close the cycle** when acceptance is over: it blocks new runs. You can reopen it.
- **Automated results** from the pipeline (JUnit format) go into the same cycle and count like the others.
- The title of a bug created from a step currently contains a piece of Italian even in the English interface.

## Learn more

- [Test management](../../test-management.md) (in Italian): plan, cases, cycles, risk-based regression, AI-proposed cases, the test tool and permissions.
- [Automated test API](../../api-test.md) (in Italian): how the pipeline sends JUnit results.
- [ALM/Quality Center](../../devsecops-alm.md) (in Italian): when tests stay in ALM.
- [Releases and certification](../../rilasci.md) (in Italian): where the cycle result reaches the change.
- [Approvals](../../approvazioni.md) and [Four eyes](../../quattro-occhi.md) (in Italian): who decides and who approves changes.

## Next chapter

[Chapter 8: Risks, incidents and compliance](08-rischi-conformita.md)
