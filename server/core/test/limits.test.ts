import { expect, test } from "bun:test";
import { addressBucket } from "../src/limits/address.ts";
import { RATE_LIMITS } from "../src/limits/limiter.ts";
import { createMemoryRateLimiter } from "../src/limits/memory-limiter.ts";
import { relayUsage } from "../src/database/schema.ts";
import {
  createStoredRelayUsage,
  deletePastUsage,
  reservedSeconds,
} from "../src/store/relay-usage.ts";
import { createTestClock } from "./support/clock.ts";
import { createTestDatabase } from "./support/database.ts";

test("the memory limiter counts per rule and key and resets each minute", async () => {
  const clock = createTestClock(0);
  const limiter = createMemoryRateLimiter(clock);
  for (let count = 0; count < RATE_LIMITS["sign-in"]; count += 1) {
    expect(await limiter.consume("sign-in", "a")).toBe(true);
  }
  expect(await limiter.consume("sign-in", "a")).toBe(false);
  expect(await limiter.consume("sign-in", "b")).toBe(true);
  expect(await limiter.consume("pairing-create", "a")).toBe(true);
  clock.advance(60_000);
  expect(await limiter.consume("sign-in", "a")).toBe(true);
});

test("a burst spanning the clock minute still counts as one sign-in window", async () => {
  const clock = createTestClock(59_900);
  const limiter = createMemoryRateLimiter(clock);
  for (let i = 0; i < RATE_LIMITS["sign-in"]; i += 1)
    expect(await limiter.consume("sign-in", "a")).toBe(true);
  clock.advance(200);
  expect(await limiter.consume("sign-in", "a")).toBe(false);
  clock.advance(59_800);
  expect(await limiter.consume("sign-in", "a")).toBe(true);
});

test("addresses in one IPv6 network share a bucket", () => {
  expect(addressBucket("2001:db8:1:2:aaaa::1")).toBe("2001:db8:1:2::/64");
  expect(addressBucket("2001:0db8:0001:0002::ffff")).toBe("2001:db8:1:2::/64");
  expect(addressBucket("2001:db8::1")).toBe("2001:db8:0:0::/64");
  expect(addressBucket("::1")).toBe("0:0:0:0::/64");
  expect(addressBucket("::ffff:192.0.2.7")).toBe("192.0.2.7");
  expect(addressBucket("192.0.2.7")).toBe("192.0.2.7");
});

test("relay time is reserved per account and month, never past the limit", async () => {
  const database = createTestDatabase();
  const usage = createStoredRelayUsage(database, 100);
  const december = new Date("2026-12-31T23:59:00Z");
  const january = new Date("2027-01-01T00:00:00Z");
  const reserved = await Promise.all(
    Array.from({ length: 5 }, () => usage.reserve("ada", 30, december)),
  );
  expect(reserved.filter(Boolean)).toHaveLength(3);
  expect(await usage.reserve("ada", 10, december)).toBe(true);
  expect(await usage.reserve("ada", 1, december)).toBe(false);
  expect(await usage.reserve("bob", 101, december)).toBe(false);
  expect(await usage.reserve("bob", 100, december)).toBe(true);
  expect(await usage.reserve("ada", 100, january)).toBe(true);
  await usage.giveBack("ada", 20, december);
  expect(await usage.reserve("ada", 20, december)).toBe(true);
  await usage.giveBack("bob", 500, december);
  expect(await usage.reserve("bob", 101, december)).toBe(false);
});

test("the shared limit applies to new rows and updates without losing individual limits", async () => {
  const usage = createStoredRelayUsage(createTestDatabase(), 90, 120);
  const december = new Date("2026-12-31T23:59:50Z");
  const january = new Date("2027-01-01T00:00:00Z");
  expect(await usage.reserve("ada", 60, december)).toBe(true);
  expect(await usage.reserve("ada", 31, december)).toBe(false);
  expect(await usage.reserve("bob", 60, december)).toBe(true);
  expect(await usage.reserve("ada", 1, december)).toBe(false);
  expect(await usage.reserve("cam", 1, december)).toBe(false);
  await usage.giveBack("bob", 30, december);
  expect(await usage.reserve("ada", 30, december)).toBe(true);
  expect(await usage.reserve("ada", 90, january)).toBe(true);
  expect(await usage.reserve("cam", 31, january)).toBe(false);
});

test("daily limits hold for concurrent accounts and start again at midnight UTC", async () => {
  const database = createTestDatabase();
  const usage = createStoredRelayUsage(database, 90, 120, "day");
  const evening = new Date("2026-12-30T23:59:59.999Z");
  const midnight = new Date("2026-12-31T00:00:00Z");
  const accounts = ["ada", "bob", "cam", "ada", "bob", "cam"];
  const reserved = await Promise.all(
    accounts.map((account) => usage.reserve(account, 30, evening)),
  );
  expect(reserved.filter(Boolean)).toHaveLength(4);
  expect(await usage.reserve("dan", 1, evening)).toBe(false);
  expect(await usage.reserve("ada", 91, midnight)).toBe(false);
  expect(await usage.reserve("ada", 90, midnight)).toBe(true);
  expect(await usage.reserve("ada", 1, midnight)).toBe(false);
  expect(await usage.reserve("bob", 31, midnight)).toBe(false);
  await usage.giveBack("ada", 30, evening);
  expect(await reservedSeconds(database, "ada", "2026-12-31")).toBe(90);
  expect(await usage.reserve("dan", 30, evening)).toBe(true);
});

test("daily and monthly usage share a table without counting each other", async () => {
  const database = createTestDatabase();
  const at = new Date("2026-12-31T12:00:00Z");
  const monthly = createStoredRelayUsage(database, 100, 150);
  const daily = createStoredRelayUsage(database, 60, 90, "day");
  expect(await monthly.reserve("ada", 100, at)).toBe(true);
  expect(await daily.reserve("ada", 60, at)).toBe(true);
  expect(await daily.reserve("bob", 30, at)).toBe(true);
  expect(await monthly.reserve("bob", 50, at)).toBe(true);
  expect(await monthly.reserve("cam", 1, at)).toBe(false);
  expect(await daily.reserve("cam", 1, at)).toBe(false);
});

test("cleanup drops past days and months and keeps the current ones", async () => {
  const database = createTestDatabase();
  const periods = ["2026-11", "2026-11-30", "2026-12", "2026-12-30", "2026-12-31", "2027-01-01"];
  await database
    .insert(relayUsage)
    .values(periods.map((month) => ({ userHash: "ada", month, seconds: 60 })));
  await deletePastUsage(database, new Date("2026-12-31T00:17:00Z"));
  const rows = await database.select().from(relayUsage).orderBy(relayUsage.month);
  expect(rows.map(({ month }) => month)).toEqual(["2026-12", "2026-12-31", "2027-01-01"]);
});
