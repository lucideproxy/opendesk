import { parseArgs } from "node:util";
import { unstable_readConfig } from "wrangler";

const { values } = parseArgs({
  options: { config: { type: "string", short: "c", default: "wrangler.jsonc" } },
});

const { PUBLIC_ORIGIN: origin } = unstable_readConfig({ config: values.config }).vars;
if (typeof origin !== "string" || !origin) {
  console.error(`opendesk: nothing was deployed, PUBLIC_ORIGIN is not set in ${values.config}`);
  process.exitCode = 1;
}
