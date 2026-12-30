import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { installWay } from "../src/lib/installApp.ts";

const SAFARI_MAC =
  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15";
const CHROME_MAC =
  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36";
const IPHONE =
  "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1";

const way = (userAgent: string, over = {}) =>
  installWay({ installed: false, prompt: false, touchPoints: 0, userAgent, ...over });

test("each browser gets the way that works there", () => {
  assert.equal(way(CHROME_MAC, { prompt: true }), "prompt");
  assert.equal(way(CHROME_MAC), "none");
  assert.equal(way(SAFARI_MAC), "mac");
  assert.equal(way(SAFARI_MAC, { touchPoints: 5 }), "ios");
  assert.equal(way(IPHONE), "ios");
  assert.equal(way(IPHONE, { installed: true }), "none");
});

test("the manifest icons exist with the declared size", () => {
  const pub = new URL("../public/", import.meta.url);
  const manifest = JSON.parse(readFileSync(new URL("manifest.webmanifest", pub), "utf8"));
  for (const icon of manifest.icons) {
    const png = readFileSync(new URL(`.${icon.src}`, pub));
    assert.equal(`${png.readUInt32BE(16)}x${png.readUInt32BE(20)}`, icon.sizes);
  }
});
