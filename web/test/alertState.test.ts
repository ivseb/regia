import { test } from "node:test";
import assert from "node:assert/strict";
import { alertState, deviceNames } from "../src/lib/alertState.ts";

const CHROME =
  "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36";
const IPHONE =
  "Mozilla/5.0 (iPhone; CPU iPhone OS 18_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.5 Mobile/15E148 Safari/604.1";
const MAC =
  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.5 Safari/605.1.15";
const base = { supported: true, permission: "granted", chosen: true, userAgent: CHROME, touchPoints: 0 };

test("alerts are on only with the permission and the choice of who is signed in", () => {
  assert.equal(alertState(base), "on");
  assert.equal(alertState({ ...base, chosen: false }), "off");
  assert.equal(alertState({ ...base, permission: "default" }), "off");
  assert.equal(alertState({ ...base, permission: "denied" }), "denied");
});

test("an iPhone or an iPad has to install Regia first", () => {
  assert.equal(alertState({ ...base, supported: false, userAgent: IPHONE, touchPoints: 5 }), "ios");
  assert.equal(alertState({ ...base, supported: false, userAgent: MAC, touchPoints: 5 }), "ios");
  assert.equal(alertState({ ...base, supported: false, userAgent: MAC }), "none");
});

test("a device is named after its browser and system", () => {
  assert.deepEqual(deviceNames(CHROME), { browser: "Chrome", system: "Windows" });
  assert.deepEqual(deviceNames(`${CHROME} Edg/143.0.0.0`), { browser: "Edge", system: "Windows" });
  assert.deepEqual(deviceNames(IPHONE), { browser: "Safari", system: "iPhone" });
  assert.deepEqual(deviceNames(MAC), { browser: "Safari", system: "Mac" });
});
