import { MIN_PASSWORD_LENGTH, type ServerConfig } from "@opendesk/protocol";
import { cn } from "cn";
import { type SyntheticEvent, useState } from "react";
import { Button, buttonVariants } from "@/components/ui/button";
import { auth, expectAuth, requireSuccess } from "../api/auth.ts";
import { getServerConfig } from "../api/config.ts";
import { BrandMark } from "../components/brand-mark.tsx";
import { HelpLink } from "../components/help-link.tsx";
import { ErrorNotice } from "../components/notice.tsx";
import { CenteredCard } from "../components/page.tsx";
import { PendingButton } from "../components/pending-button.tsx";
import { TextField } from "../components/text-field.tsx";
import { UserFacingError } from "../lib/errors.ts";
import { formText } from "../lib/form-text.ts";
import { useTask } from "../lib/use-task.ts";
import { CheckEmail } from "./check-email.tsx";
import { ForgotPassword, requestReset } from "./forgot-password.tsx";

type Step =
  | { name: "sign-in" }
  | { name: "sign-up" }
  | { name: "forgot" }
  | { name: "check-email"; description: string; resend: () => Promise<void> };

type SignInProps = {
  name: string;
  onConfirmEmail?: (() => void) | undefined;
  securityEvents?: ServerConfig["securityEvents"];
  signupAllowed: boolean;
  sendsEmail: boolean;
  onSignupChanged: () => Promise<void>;
};

const SIGNUP_CLOSED = "Sign-up has closed on this server. Sign in with an existing account.";

export function SignIn({
  name,
  securityEvents,
  signupAllowed,
  sendsEmail,
  onSignupChanged,
  onConfirmEmail,
}: SignInProps) {
  const [step, setStep] = useState<Step>({ name: "sign-in" });
  const task = useTask();
  const creating = step.name === "sign-up" && signupAllowed;

  function goTo(next: Step) {
    task.fail(null);
    setStep(next);
  }

  function awaitConfirmation(email: string) {
    onConfirmEmail?.();
    setStep({
      name: "check-email",
      description:
        `Open the link we sent to ${email}.` +
        (onConfirmEmail ? " Then return to this tab to add your computer." : ""),
      resend: () => expectAuth(auth.sendVerificationEmail({ email })),
    });
  }

  function awaitReset(email: string) {
    setStep({
      name: "check-email",
      description: `If ${email} has an account, a link is on its way.`,
      resend: () => requestReset(email),
    });
  }

  async function signIn(email: string, password: string) {
    const result = await auth.signIn.email({ email, password });
    if (result.error?.code === "EMAIL_NOT_VERIFIED") {
      await expectAuth(auth.sendVerificationEmail({ email }));
      awaitConfirmation(email);
      return;
    }
    requireSuccess(result);
  }

  async function createAccount(account: { email: string; password: string; name: string }) {
    try {
      await expectAuth(auth.signUp.email(account));
    } catch (cause) {
      if ((await getServerConfig()).signup) throw cause;
      setStep({ name: "sign-in" });
      await onSignupChanged();
      throw new UserFacingError(SIGNUP_CLOSED);
    }
    if (sendsEmail) awaitConfirmation(account.email);
    await onSignupChanged();
  }

  function submit(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const email = formText(form, "email").trim();
    const password = formText(form, "password");
    void task.run(() =>
      creating
        ? createAccount({ email, password, name: formText(form, "name").trim() })
        : signIn(email, password),
    );
  }

  const backToSignIn = () => goTo({ name: "sign-in" });
  if (step.name === "check-email") {
    return <CheckEmail description={step.description} resend={step.resend} onBack={backToSignIn} />;
  }
  if (step.name === "forgot") return <ForgotPassword onSent={awaitReset} onBack={backToSignIn} />;

  return (
    <>
      <BrandMark className="h-8" />
      <CenteredCard scene="desk" title={creating ? "Create an account" : `Sign in to ${name}`}>
        <form className="grid gap-4" onSubmit={submit}>
          {creating ? <TextField label="Name" name="name" autoComplete="name" required /> : null}
          <TextField label="Email" name="email" type="email" autoComplete="username" required />
          <TextField
            key={step.name}
            label="Password"
            name="password"
            type="password"
            autoComplete={creating ? "new-password" : "current-password"}
            placeholder={creating ? `At least ${MIN_PASSWORD_LENGTH} characters` : undefined}
            minLength={creating ? MIN_PASSWORD_LENGTH : 1}
            required
          />
          {securityEvents ? (
            <p className="text-muted-foreground text-sm">
              {securityEvents === "ip"
                ? "This server logs sign-in and connection activity, including your IP address, to detect abuse."
                : "This server logs sign-in and connection activity with hashed account IDs to detect abuse."}
            </p>
          ) : null}
          {task.error ? <ErrorNotice message={task.error} /> : null}
          <PendingButton type="submit" pending={task.pending}>
            {creating ? "Create account" : "Sign in"}
          </PendingButton>
        </form>
      </CenteredCard>
      <div className="flex flex-wrap justify-center">
        {sendsEmail && !creating ? (
          <Button
            variant="link"
            className="text-muted-foreground"
            onClick={() => goTo({ name: "forgot" })}
          >
            Forgot password?
          </Button>
        ) : null}
        {signupAllowed ? (
          <Button
            variant="link"
            className="text-muted-foreground"
            onClick={() => goTo({ name: creating ? "sign-in" : "sign-up" })}
          >
            {creating ? "Sign in instead" : "Create an account"}
          </Button>
        ) : null}
        <HelpLink className={cn(buttonVariants({ variant: "link" }), "text-muted-foreground")} />
      </div>
    </>
  );
}
