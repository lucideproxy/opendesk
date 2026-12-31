import { fileURLToPath } from "node:url";
import { readServerOrigin } from "./config.ts";
import { buildWebAssets } from "./web-assets.ts";

const folder = fileURLToPath(new URL("../dist/", import.meta.url));
const assets = await buildWebAssets(readServerOrigin(process.env["OPENDESK_URL"]));
for (const [name, content] of assets) await Bun.write(`${folder}${name}`, content);
console.log(`Built ${folder}`);
