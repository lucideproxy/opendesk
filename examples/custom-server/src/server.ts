import { join } from "node:path";
import { readSettings, startServer } from "@opendesk/selfhost";

const settings = readSettings({ HOST: "127.0.0.1", SIGNUP: "closed", ...process.env });
const startedAt = new Date();
const {
  outputs: [script],
} = await Bun.build({
  entrypoints: [join(import.meta.dir, "status.ts")],
  target: "browser",
});
if (!script) throw new Error("The status page did not build");
const files = new Map<string, Blob>([
  ["/", Bun.file(join(import.meta.dir, "../public/index.html"))],
  ["/status.js", script],
  ["/status.css", Bun.file(join(import.meta.dir, "../public/status.css"))],
]);

const server = await startServer(settings, {
  application(request) {
    if (new URL(request.url).pathname !== "/app/status") return new Response(null, { status: 404 });
    if (request.method !== "GET" && request.method !== "HEAD") {
      return new Response(null, { status: 405, headers: { allow: "GET, HEAD" } });
    }
    return Response.json({ startedAt }, { headers: { "cache-control": "no-store" } });
  },
  dashboard(request) {
    const file = files.get(new URL(request.url).pathname);
    if (!file) {
      return new Response("Not found", { status: 404, headers: { "content-type": "text/plain" } });
    }
    return new Response(file, {
      headers: { "cache-control": "no-cache" },
    });
  },
});

console.log(
  `Status page listening on port ${server.port} for ${settings.configuration.publicOrigin}`,
);

function shutDown() {
  server.stop().catch((error: unknown) => {
    console.error("Could not shut down the server", error);
    process.exitCode = 1;
  });
}

process.once("SIGTERM", shutDown);
process.once("SIGINT", shutDown);
