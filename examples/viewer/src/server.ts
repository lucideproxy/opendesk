import { readServerOrigin } from "./config.ts";
import { serveSite } from "./site.ts";
import { buildWebAssets } from "./web-assets.ts";

const serverOrigin = readServerOrigin(process.env["OPENDESK_URL"]);
const assets = await buildWebAssets(serverOrigin);
const { url } = serveSite(serverOrigin, assets, Number(process.env["PORT"] || "3000"));
console.log(`Open ${url.href}`);
