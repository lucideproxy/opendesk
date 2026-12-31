import { accountSection } from "./sections/accounts.ts";
import { admissionSection } from "./sections/admission.ts";
import { attemptSection } from "./sections/attempts.ts";
import { brandingEnvironment, brandingSection } from "./sections/branding.ts";
import { closedSignupSection } from "./sections/closed-signup.ts";
import { configurationSection } from "./sections/configuration.ts";
import { expectedUserSection } from "./sections/expected-user.ts";
import { firstSignupSection } from "./sections/first-signup.ts";
import { formFactorSection } from "./sections/form-factor.ts";
import { managementSection } from "./sections/management.ts";
import { pairingSection } from "./sections/pairing.ts";
import {
  dailyRelayLimitSection,
  relayLimitSection,
  totalRelayLimitSection,
} from "./sections/relay-limit.ts";
import { removalSection } from "./sections/removal.ts";
import { replacementSection } from "./sections/replacement.ts";
import { retirementSection } from "./sections/retirement.ts";
import { signalingSection } from "./sections/signaling.ts";
import {
  type ContractRunner,
  type ContractServer,
  contractEnvironment,
  type Section,
  type StartServer,
} from "./support/server.ts";

export {
  type ContractRunner,
  type ContractServer,
  contractEnvironment,
  type StartServer,
} from "./support/server.ts";

function runSections(
  runner: ContractRunner,
  start: () => Promise<ContractServer>,
  sections: Section[],
): void {
  let running: ContractServer | undefined;
  runner.beforeAll(async () => {
    running = await start();
  });
  runner.afterAll(async () => {
    await running?.stop();
  });
  const server = () => {
    if (!running) throw new Error("the contract server is not running");
    return running;
  };
  for (const section of sections) section(runner, server);
}

export function runServerContract(runner: ContractRunner, start: StartServer): void {
  runner.describe("server contract", () => {
    runSections(runner, () => start(contractEnvironment), [
      configurationSection,
      accountSection,
      pairingSection,
      managementSection,
      expectedUserSection,
      admissionSection,
      signalingSection,
      formFactorSection,
      attemptSection,
      removalSection,
      replacementSection,
      retirementSection,
    ]);
  });
  const variants: [string, Record<string, string>, Section][] = [
    ["branding", brandingEnvironment, brandingSection],
    ["closed signup", { SIGNUP: "closed" }, closedSignupSection],
    ["default signup", { SIGNUP: "" }, firstSignupSection],
    ["a relay limit", { RELAY_MINUTES_PER_MONTH: "15" }, relayLimitSection],
    [
      "a shared relay limit",
      { RELAY_TOTAL_MINUTES_PER_MONTH: "15", RELAY_MINUTES_PER_MONTH: "10" },
      totalRelayLimitSection,
    ],
    [
      "a daily relay limit",
      { RELAY_TOTAL_MINUTES_PER_DAY: "15", RELAY_MINUTES_PER_DAY: "10" },
      dailyRelayLimitSection,
    ],
  ];
  for (const [name, changes, section] of variants) {
    runner.describe(`server contract with ${name}`, () => {
      runSections(runner, () => start({ ...contractEnvironment, ...changes }), [section]);
    });
  }
}
