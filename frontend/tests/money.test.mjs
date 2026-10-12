import assert from "node:assert/strict";
import { test } from "node:test";
import { moneyLabel, moneyText, parseMoney } from "../src/money.ts";

test("sale proceeds and losses retain their sign and exact cents", () => {
  for (const [amount, expected] of [
    [0, "0.00"],
    [1, "0.01"],
    [50, "0.50"],
    [150, "1.50"],
    [-1, "-0.01"],
    [-50, "-0.50"],
    [-150, "-1.50"],
    [-100, "-1.00"],
    [100000000000, "1000000000.00"],
  ]) {
    assert.equal(moneyText(amount), expected);
    assert.equal(moneyLabel(amount, "CAD"), `CAD ${expected}`);
  }
  assert.equal(moneyText(null), "");
  assert.equal(moneyLabel(undefined, "USD"), "—");
});

test("money inputs produce exact cents within the server's limits", () => {
  assert.equal(parseMoney(" "), null);
  assert.equal(parseMoney(" 0.29 "), 29);
  assert.equal(parseMoney("12.3"), 1230);
  assert.equal(parseMoney("12"), 1200);
  assert.equal(parseMoney("1000000000.00"), 100000000000);
  for (const invalid of ["-1", "1.234", "1e2", "NaN", "1,000", "1000000000.01"]) {
    assert.throws(() => parseMoney(invalid));
  }
});
