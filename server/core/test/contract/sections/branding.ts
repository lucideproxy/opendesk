import assert from "node:assert/strict";
import { ServerConfig } from "@opendesk/protocol";
import { ApiClient, expectBody } from "../support/client.ts";
import type { Section } from "../support/server.ts";

export const brandingEnvironment = {
  SERVER_NAME: "Acme & Co",
  ACCENT_COLOR: "#2f6bff",
  HELP_URL: "https://help.example/remote",
  MAC_DOWNLOAD_URL: "/files/OpenDesk.zip",
  WINDOWS_DOWNLOAD_URL: "https://files.example/setup.exe",
};

export const brandingSection: Section = ({ describe, test }, server) => {
  describe("with branding", () => {
    test("reports it to visitors who are not signed in", async () => {
      const reply = await new ApiClient(server()).get("/api/config");
      const { name, branding } = expectBody(reply, 200, ServerConfig);
      assert.equal(name, "Acme & Co");
      assert.deepEqual(branding, {
        accent: "#2f6bff",
        logo: null,
        helpUrl: "https://help.example/remote",
        downloads: {
          mac: "https://opendesk.example/files/OpenDesk.zip",
          windows: "https://files.example/setup.exe",
        },
      });
    });
  });
};
