import { test } from "node:test";
import assert from "node:assert/strict";
import { groupOf, groupState, groupedKinds, withChannel } from "../src/pages/auth/notificationKinds.ts";

const pref = (kind: string, in_app = true, email = true, mandatory = false) => ({ kind, in_app, email, mandatory });

test("the kinds of a disabled module are hidden and keep their choice", () => {
  const all = [pref("approval"), pref("timesheet", false), pref("comment")];
  const groups = groupedKinds(all, (m) => m !== "timesheet", false);
  assert.deepEqual(
    groups.map((g) => [g.group, g.kinds.map((k) => k.kind)]),
    [
      ["waiting", ["approval"]],
      ["info", ["comment"]],
    ],
  );
  const saved = withChannel(all, groups[0].kinds, "in_app", false);
  assert.deepEqual(
    saved.map((k) => k.in_app),
    [false, false, true],
  );
});

test("requesters only see the kinds of the portal", () => {
  const groups = groupedKinds([pref("mention"), pref("approval"), pref("phase"), pref("role")], () => true, true);
  assert.deepEqual(
    groups.flatMap((g) => g.kinds.map((k) => k.kind)),
    ["mention", "phase"],
  );
});

test("a mandatory kind never changes in the app, but its email does", () => {
  const all = [pref("org", true, true, true), pref("comment", false)];
  assert.equal(groupState(all, "in_app"), "none");
  assert.equal(groupState([pref("comment", false), pref("phase")], "in_app"), "some");
  assert.equal(groupState(all, "email"), "all");
  assert.equal(withChannel(all, all, "in_app", false)[0].in_app, true);
  assert.equal(withChannel(all, all, "email", false)[0].email, false);
});

test("a kind unknown to the interface stays visible", () => {
  assert.equal(groupOf("something_new"), "work");
});
