import { MIN_PASSWORD_LENGTH } from "@opendesk/protocol";
import { type SyntheticEvent, useState } from "react";
import { buttonVariants } from "@/components/ui/button";
import { auth, requireSuccess } from "../api/auth.ts";
import { BrandMark } from "../components/brand-mark.tsx";
import { ErrorNotice } from "../components/notice.tsx";
import { CenteredCard } from "../components/page.tsx";
import { PendingButton } from "../components/pending-button.tsx";
import { TextField } from "../components/text-field.tsx";
import { UserFacingError } from "../lib/errors.ts";
import { formText } from "../lib/form-text.ts";
import { HOME } from "../lib/router.ts";
import { useLinkToken } from "../lib/use-link-token.ts";
import { useTask } from "../lib/use-task.ts";

const LINK_ENDED = "This link has expired or was already used. Get a new one.";

async function choosePassword(token: string, newPassword: string): Promise<void> {
  const result = await auth.resetPassword({ token, newPassword });
  if (result.error?.code === "INVALID_TOKEN") throw new UserFacingError(LINK_ENDED);
  requireSuccess(result);
}

export function ResetPassword() {
  const token = useLinkToken();
  const [changed, setChanged] = useState(false);
  const task = useTask();

  function submit(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    const password = formText(new FormData(event.currentTarget), "password");
    void task.run(async () => {
      await choosePassword(token, password);
      setChanged(true);
    });
  }

  if (changed) {
    return (
      <CenteredCard scene="desk" title="Password changed" focusTitle>
        <a href={HOME} className={buttonVariants()}>
          Sign in
        </a>
      </CenteredCard>
    );
  }

  return (
    <>
      <BrandMark className="h-8" />
      <CenteredCard scene="desk" title="Choose a new password">
        {token ? (
          <form className="grid gap-4" onSubmit={submit}>
            <TextField
              label="New password"
              name="password"
              type="password"
              autoComplete="new-password"
              placeholder={`At least ${MIN_PASSWORD_LENGTH} characters`}
              minLength={MIN_PASSWORD_LENGTH}
              required
            />
            {task.error ? <ErrorNotice message={task.error} /> : null}
            <PendingButton type="submit" pending={task.pending}>
              Save
            </PendingButton>
          </form>
        ) : (
          <ErrorNotice message="Open the whole reset link again." />
        )}
      </CenteredCard>
    </>
  );
}
