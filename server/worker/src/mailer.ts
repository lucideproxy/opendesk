import { waitUntil } from "cloudflare:workers";
import { type Configuration, describeError, type Log, type Mailer } from "@dididesk/server";
import type { WorkerEnvironment } from "./environment.ts";

type MailEnvironment = Pick<WorkerEnvironment, "EMAIL" | "EMAIL_FROM">;

export function createMailer(
  { EMAIL: binding, EMAIL_FROM: email }: MailEnvironment,
  { name }: Configuration,
  log: Log,
): Mailer | null {
  if (!email) return null;
  return {
    send(mail) {
      const sent = binding.send({ ...mail, from: { email, name } }).then(
        () => undefined,
        (error: unknown) =>
          log({ level: "error", message: "email not sent", error: describeError(error) }),
      );
      waitUntil(sent);
    },
  };
}
