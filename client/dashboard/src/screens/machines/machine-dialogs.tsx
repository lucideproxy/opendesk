import type { Machine } from "@opendesk/protocol";
import { type RefObject, useRef } from "react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { endSessions, removeMachine, renameMachine } from "../../api/machines.ts";
import { ConfirmDialog } from "../../components/confirm-dialog.tsx";
import { CopyField } from "../../components/copy-field.tsx";
import { FormDialog } from "../../components/form-dialog.tsx";
import { PendingButton } from "../../components/pending-button.tsx";
import { TextField } from "../../components/text-field.tsx";
import { formText } from "../../lib/form-text.ts";
import { hardware } from "../../lib/hardware.ts";
import { useMachines } from "../../lib/machines.tsx";
import { useTask } from "../../lib/use-task.ts";

type DialogProps = { machine: Machine; onClose: () => void; onDone: () => Promise<void> };

export function RenameDialog({ machine, onClose, onDone }: DialogProps) {
  const { userId } = useMachines();
  const task = useTask();

  function submit(form: FormData) {
    const name = formText(form, "name").trim();
    if (!name) {
      task.fail("Give the machine a name.");
      return;
    }
    void task.run(async () => {
      await renameMachine(machine.id, name, userId);
      await onDone();
      onClose();
    });
  }

  return (
    <FormDialog
      title="Rename machine"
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
        label="Name"
        name="name"
        defaultValue={machine.name}
        maxLength={64}
        autoComplete="off"
        error={task.error}
      />
    </FormDialog>
  );
}

type RemoveDialogProps = DialogProps & { heading: RefObject<HTMLElement | null> };

export function RemoveDialog({ machine, heading, onClose, onDone }: RemoveDialogProps) {
  const { userId } = useMachines();
  const removed = useRef(false);

  return (
    <ConfirmDialog
      title={`Remove ${machine.name}?`}
      description="You’ll need to sign in on that computer again to add it back."
      action="Remove"
      finalFocus={() => (removed.current ? heading.current : true)}
      onClose={onClose}
      onConfirm={async () => {
        await removeMachine(machine.id, userId);
        removed.current = true;
        await onDone();
      }}
    />
  );
}

export function DisconnectDialog({ machine, onClose }: Pick<DialogProps, "machine" | "onClose">) {
  const { userId } = useMachines();
  return (
    <ConfirmDialog
      title={`Disconnect everyone from ${machine.name}?`}
      description="Running sessions end now. Nobody loses access."
      action="Disconnect"
      onClose={onClose}
      onConfirm={() => endSessions(machine.id, userId)}
    />
  );
}

export function DetailsDialog({ machine, onClose }: Pick<DialogProps, "machine" | "onClose">) {
  return (
    <Dialog open onOpenChange={(open) => (open ? undefined : onClose())}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle className="pr-8 leading-snug wrap-anywhere">{machine.name}</DialogTitle>
          <DialogDescription>{hardware(machine).label}</DialogDescription>
        </DialogHeader>
        <CopyField label="Machine ID" value={machine.id} />
        <CopyField label="Host key" value={machine.hostKey} />
      </DialogContent>
    </Dialog>
  );
}
