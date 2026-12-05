# Testing: cases, plans and runs

*Chapter 7 · 10 minutes · for testers and test leads*

[![Watch the video: Testing, cases, plans and runs (2 min)](../video/07-test.en.jpg)](../video/07-test.en.mp4)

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

## Write the cases

1. Open **Tests** in the menu. You land on the **Test plan**. Choose the workspace at the top. Folders are on the left, the cases of the chosen folder on the right.
   - There is no "New plan" button: the plan is the folders. A good habit is one folder per release, such as "Instant payments · Mobile app 3.2.0".
   - Each case shows its key (for example TC-12), its number of steps, how many items it verifies and its last result.
2. Choose the release folder. It already holds two cases: "Instant transfer under the daily limit" and "Transfer over the limit: refusal with a clear message".
3. One scenario is missing: the beneficiary's bank does not answer. Press **New case**, type the title ("Beneficiary not reachable") and press **Create and write the steps**. The folder you were in is already suggested.
4. The case page opens on the **Steps** tab. Write the **Preconditions** (what must be true before you start). Then, for each step, write the **Action** and the **Expected result**. The **Data** field is for exact values, such as an amount.
5. Press **Add a step** for a second step. **Save the steps** creates a new version. Old versions stay, and a run remembers which one it used.

## Plan the cycle

1. In **Tests** open the **Cycles** tab. A cycle gathers the cases to try on one version of an application, in one environment (here "acceptance").
2. To find a cycle, type its name, version or change number in the search box and press **Search**.
3. If the cycle does not exist, create it with **New cycle**: name, application, version, environment and **Change number**. That number ties the cycle to the release certification.
4. Open the cycle and press **Plan cases**. Choose the space and **All the cases of a folder**, then **Add to the cycle**. Regia includes subfolders and skips cases already in the cycle.
5. The cycle page shows the percentage run, the counts by result and the **Planned cases**, each with its last result.

## Run a case

1. In **Planned cases** press **Run** on the case to try. The run copies the steps of the case's current version.
2. For each step press **Passed**, **Failed**, **Blocked** or **N/A**. If a step fails or is blocked the **Actual result** field appears: write what really happened. In the instant payments test, above the limit the app shows "Technical error 500" instead of the expected message.
3. Under the failed step press **Create the bug from this step**. The description writes itself: case, cycle, version, environment, change, step, data, expected and actual result. Check the title and priority and press **Create the bug**.
4. Record the other steps and press **Finish**. The result is worked out from the steps: one failed step is enough to fail the case.
5. If you made a mistake, **Cancel the run** deletes it, as long as it has not opened bugs.

## Who does what, in short

- The **Test manager** writes cases and folders, creates cycles and plans cases.
- The **Tester** runs the cases and records the result of each step.
- Developers receive the **bug** opened from the failed step, with all the data to reproduce it.
- Whoever approves the change reads the result in the **release certification**.
- The same people can hold several roles: in small teams the author of a case also runs it.

## Find the result again

1. Go back to the cycle. The cases show their result, the failed case points to its open bug, and **Defects found** lists it at the bottom.
2. On the cycle page the **Change number** is a link. Open it: this is the **Release certification**, where the cycle's tests and open defects appear next to the release and the other checks.
3. The certification says plainly when there are findings, such as a failed test or an open high-severity defect, so whoever approves the change reads them before deciding.

## If something looks wrong

- **You do not see Tests in the menu.** The module is off: an administrator switches it on in **Configuration → Modules**.
- **New case or Run is missing.** You do not have the right role. The page says which one is needed and who can grant it.
- **You cannot find the cycle.** Search by change number: it is the most precise identifier, and two cycles can share a name.
- **The case does not show up in the cycle.** Check that it is in the folder you chose and not obsolete: obsolete cases are skipped.
- **A step does not keep its result.** The **Actual result** field is saved when you leave it: press the result button again if needed.
- **You wrote steps while a colleague changed them.** Regia does not overwrite: it warns you that the steps have changed.

## Good to know

- **Who can do what.** Writing cases and cycles belongs to the Test manager, running belongs to the Tester. Without the role you see the status and who can grant it.
- **A failed case is not fixed by hand.** After the fix, run the case again: the new result goes on the planned case and is the one the certification and the gate count.
- **A case with runs** cannot be removed from the cycle: mark it not applicable instead.
- **Close the cycle** when acceptance is over: it blocks new runs. You can reopen it.
- **Automated results** from the pipeline (JUnit format) go into the same cycle and count like the others.
- **The test tool** is chosen in **Configuration → Test management**: Regia, ALM or both.
- The title of a bug created from a step currently contains a piece of Italian even in the English interface.

## Learn more

- [Test management](../../test-management.md) (in Italian): plan, cases, cycles, risk-based regression and AI-proposed cases.
- [Automated test API](../../api-test.md) (in Italian): how the pipeline sends JUnit results.
- [ALM/Quality Center](../../devsecops-alm.md) (in Italian): when tests stay in ALM.
- [Releases and certification](../../rilasci.md) (in Italian): where the cycle result reaches the change.

## Next chapter

[Chapter 8: Risks, incidents and compliance](08-rischi-conformita.md)
