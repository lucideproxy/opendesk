import { expect, test } from "bun:test";
import * as v from "valibot";
import { FormFactor, Machine, readFormFactor } from "../src/index.ts";

const machine = {
  id: "machine_0123456789AB",
  name: "Studio Mac",
  platform: "macos",
  hostKey: "A".repeat(43),
  online: false,
  lastSeenAt: null,
};

test("accepts exactly the known form factors", () => {
  const known = ["laptop", "desktop", "all-in-one", "mini", "studio"];
  expect<string[]>([...FormFactor.options]).toEqual(known);
  for (const value of known) expect<string | null>(readFormFactor(value)).toBe(value);
  const malformed = ["", "Laptop", " laptop", "tower", "laptop, desktop", "null", null, undefined];
  for (const value of malformed) expect(readFormFactor(value)).toBeNull();
});

test("a machine may leave out its form factor but not send null or an unknown one", () => {
  expect(v.parse(Machine, machine)).toEqual(machine as Machine);
  expect(v.parse(Machine, { ...machine, formFactor: "mini" }).formFactor).toBe("mini");
  expect(v.is(Machine, { ...machine, formFactor: null })).toBe(false);
  expect(v.is(Machine, { ...machine, formFactor: "tower" })).toBe(false);
});
