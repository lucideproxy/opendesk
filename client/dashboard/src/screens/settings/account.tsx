import { MIN_PASSWORD_LENGTH } from "@opendesk/protocol";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { auth, expectAuth } from "../../api/auth.ts";
import { FormDialog } from "../../components/form-dialog.tsx";
import { ErrorNotice } from "../../components/notice.tsx";
import { PendingButton } from "../../components/pending-button.tsx";
import { TextField } from "../../components/text-field.tsx";
import { formText } from "../../lib/form-text.ts";
import { useTask } from "../../lib/use-task.ts";
import { Section } from "./section.tsx";

function PasswordDialog({ onClose, onChanged }: { onClose: () => void; onChanged: () => void }) {
  const task = useTask();

  function submit(form: FormData) {
    void task.run(async () => {
      await expectAuth(
        auth.changePassword({
          currentPassword: formText(form, "current"),
          newPassword: formText(form, "next"),
          revokeOtherSessions: true,
        }),
      );
      onChanged();
      onClose();
    });
  }

  return (
    <FormDialog
      title="Change password"
      description="This signs you out everywhere else."
      onSubmit={submit}
      onClose={onClose}
      pending={task.pending}
      action={
        <PendingButton type="submit" pending={task.pending}>
          Save
        </PendingButton>
      }
    >
      <TextField
        label="Current password"
        name="current"
        type="password"
        autoComplete="current-password"
        required
      />
      <TextField
        label="New password"
        name="next"
        type="password"
        autoComplete="new-password"
        minLength={MIN_PASSWORD_LENGTH}
        required
      />
      {task.error ? <ErrorNotice message={task.error} /> : null}
    </FormDialog>
  );
}

export function Account({ email }: { email: string }) {
  const [changing, setChanging] = useState(false);
  const [changed, setChanged] = useState(false);

  return (
    <Section
      title="Account"
      action={
        <Button size="sm" variant="outline" onClick={() => setChanging(true)}>
          Change password
        </Button>
      }
    >
      <p className="wrap-anywhere text-muted-foreground">{email}</p>
      {changed ? <p role="status">Password changed</p> : null}
      {changing ? (
        <PasswordDialog onClose={() => setChanging(false)} onChanged={() => setChanged(true)} />
      ) : null}
    </Section>
  );
}
