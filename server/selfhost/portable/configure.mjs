import { mkdirSync, writeFileSync } from "node:fs";
import { randomBytes } from "node:crypto";

mkdirSync(new URL("branding/", import.meta.url), { recursive: true });
const settings = [
  "HOST=127.0.0.1",
  "PORT=8080",
  "PUBLIC_ORIGIN=http://127.0.0.1:8080",
  "AUTH_SECRET=" + randomBytes(32).toString("hex"),
  "SERVER_NAME=OpenDesk",
  "SIGNUP=first",
  "OPENDESK_ROUTES=direct",
  "OPENDESK_DASHBOARD_DIR=dashboard",
  "OPENDESK_MIGRATIONS_DIR=migrations",
  "OPENDESK_BRANDING_DIR=branding",
  "OPENDESK_DATABASE=data/opendesk.sqlite",
  "",
];
try {
  writeFileSync(new URL(".env", import.meta.url), settings.join("\n"), {
    encoding: "utf8",
    mode: 0o600,
    flag: "wx",
  });
  console.log("Created .env for this server. Keep it private.");
} catch (error) {
  if (error.code !== "EEXIST") throw error;
  console.log("Kept your existing .env.");
}
