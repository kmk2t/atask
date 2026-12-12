import assert from "node:assert/strict";
import { test } from "node:test";
import { isAllowed } from "./check-licenses.mjs";

const allowed = new Set(["MIT", "Apache-2.0"]);

test("requires Apache-2.0 after the parenthesized choice", () => {
  assert.equal(isAllowed("(MIT OR GPL-3.0) AND Apache-2.0", new Set(["MIT"])), false);
});

test("allows one permitted OR choice and requires every part of an AND", () => {
  assert.equal(isAllowed("MIT OR GPL-3.0", allowed), true);
  assert.equal(isAllowed("(MIT AND Apache-2.0)", allowed), true);
  assert.equal(isAllowed("MIT AND GPL-3.0", allowed), false);
});

test("keeps groups in parentheses and evaluates AND before OR", () => {
  assert.equal(isAllowed("(MIT OR GPL-3.0) AND BSD-3-Clause", allowed), false);
  assert.equal(isAllowed("MIT OR GPL-3.0 AND BSD-3-Clause", allowed), true);
  assert.equal(isAllowed("GPL-3.0 AND BSD-3-Clause OR MIT", allowed), true);
  assert.equal(isAllowed("(MIT OR GPL-3.0) AND (Apache-2.0 OR BSD-3-Clause)", allowed), true);
});

test("requires the full SPDX term for a license WITH an exception", () => {
  const withException = new Set(["MIT", "Apache-2.0 WITH LLVM-exception"]);
  assert.equal(isAllowed("Apache-2.0 WITH LLVM-exception", withException), true);
  assert.equal(isAllowed("MIT WITH LLVM-exception", withException), false);
  assert.equal(isAllowed("MIT WITH", withException), false);
});

test("rejects malformed SPDX expressions", () => {
  assert.equal(isAllowed("(MIT", allowed), false);
  assert.equal(isAllowed("MIT AND", allowed), false);
  assert.equal(isAllowed("MIT )", allowed), false);
  assert.equal(isAllowed("MIT OR (Apache-2.0", allowed), false);
});
