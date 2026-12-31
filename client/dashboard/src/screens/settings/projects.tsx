import { Token } from "@opendesk/protocol";
import { Blocks, Plus } from "lucide-react";
import { useCallback, useState } from "react";
import { is } from "valibot";
import { Button } from "@/components/ui/button";
import { RequestError } from "../../api/http.ts";
import { listProjects, registerProject, removeProject } from "../../api/projects.ts";
import { FormDialog } from "../../components/form-dialog.tsx";
import { ErrorNotice } from "../../components/notice.tsx";
import { PendingButton } from "../../components/pending-button.tsx";
import { TextField } from "../../components/text-field.tsx";
import { UserFacingError } from "../../lib/errors.ts";
import { formText } from "../../lib/form-text.ts";
import { useResource } from "../../lib/use-resource.ts";
import { useTask } from "../../lib/use-task.ts";
import { keyFingerprint } from "../../sdk.ts";
import { KeyList } from "./key-list.tsx";
import { Section } from "./section.tsx";

const REFUSED_PROOF =
  "The server didn't accept this proof. It may have expired: run the key script again with this server's address, and paste the new one.";

async function loadProjects(userId: string) {
  const projects = await listProjects(userId);
  return Promise.all(
    projects.map(async ({ key, name, createdAt }) => ({
      key,
      name,
      fingerprint: await keyFingerprint(key),
      createdAt,
    })),
  );
}

function sentence(text: string): string {
  return `${text.charAt(0).toUpperCase()}${text.slice(1)}.`;
}

async function addProject(proof: string, name: string, userId: string): Promise<void> {
  try {
    await registerProject(proof, name, userId);
  } catch (cause) {
    if (!(cause instanceof RequestError)) throw cause;
    if (cause.code === "bad-request") throw new UserFacingError(REFUSED_PROOF);
    if (cause.code === "conflict") throw new UserFacingError(sentence(cause.message));
    throw cause;
  }
}

type ProjectDialogProps = { userId: string; onClose: () => void; onDone: () => Promise<void> };

function ProjectDialog({ userId, onClose, onDone }: ProjectDialogProps) {
  const task = useTask();

  function submit(form: FormData) {
    const name = formText(form, "name").trim();
    const proof = formText(form, "proof").trim();
    if (!is(Token, proof)) {
      task.fail("Paste the whole proof: one long line in three parts separated by dots.");
      return;
    }
    void task.run(async () => {
      await addProject(proof, name, userId);
      await onDone();
      onClose();
    });
  }

  return (
    <FormDialog
      title="Add project"
      description="Embed OpenDesk in your own app."
      onSubmit={submit}
      onClose={onClose}
      pending={task.pending}
      action={
        <PendingButton type="submit" pending={task.pending}>
          Add
        </PendingButton>
      }
    >
      <TextField label="Project name" name="name" maxLength={64} autoComplete="off" required />
      <TextField
        label="Key proof"
        name="proof"
        className="font-mono"
        autoComplete="off"
        spellCheck={false}
        required
        hint="Printed by your backend's key script. Never paste the private key."
        error={task.error}
      />
    </FormDialog>
  );
}

export function Projects({ userId }: { userId: string }) {
  const { data, error, reload } = useResource(useCallback(() => loadProjects(userId), [userId]));
  const [adding, setAdding] = useState(false);

  return (
    <Section
      title="Projects"
      action={
        <Button size="sm" variant="outline" onClick={() => setAdding(true)}>
          <Plus aria-hidden="true" />
          Add project
        </Button>
      }
    >
      {error ? <ErrorNotice message={error} /> : null}
      {data?.length === 0 ? (
        <p className="text-muted-foreground">Apps that embed OpenDesk show up here</p>
      ) : null}
      {data?.length ? (
        <KeyList
          entries={data}
          icon={Blocks}
          removeWarning={() => "This server will refuse requests signed with its key."}
          onRemove={async (entry) => {
            await removeProject(entry.key, userId);
            await reload();
          }}
        />
      ) : null}
      {adding ? (
        <ProjectDialog userId={userId} onClose={() => setAdding(false)} onDone={reload} />
      ) : null}
    </Section>
  );
}
