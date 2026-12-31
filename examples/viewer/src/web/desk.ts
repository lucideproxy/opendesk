import { createAccountClient } from "@opendesk/client/account";

export const desk = createAccountClient({
  serverUrl: process.env["OPENDESK_URL"] ?? location.origin,
  label: "My viewer",
  fetch: (url, init) => fetch(`${url.pathname}${url.search}`, init),
});
