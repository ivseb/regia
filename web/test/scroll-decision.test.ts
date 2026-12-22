// Lo scorrimento sulla decisione che tiene in vista il titolo (web/src/pages/elements/decisionScroll.ts). `pnpm test`.
import { test } from "node:test";
import assert from "node:assert/strict";
import { decisionScroll } from "../src/pages/elements/decisionScroll.ts";

test("decisione già in vista: non si scorre", () => {
  assert.equal(decisionScroll({ scrollY: 0, viewport: 900, titleTop: 60, decisionTop: 400, decisionBottom: 600 }), 0);
});

test("decisione sotto: si scorre il minimo per vederla intera", () => {
  assert.equal(
    decisionScroll({ scrollY: 0, viewport: 900, titleTop: 400, decisionTop: 1000, decisionBottom: 1100 }),
    216,
  );
});

test("telefono: lo scorrimento si ferma prima di nascondere il titolo", () => {
  assert.equal(decisionScroll({ scrollY: 0, viewport: 812, titleTop: 70, decisionTop: 900, decisionBottom: 1100 }), 62);
  assert.equal(decisionScroll({ scrollY: 0, viewport: 812, titleTop: 4, decisionTop: 900, decisionBottom: 1100 }), 0);
});
