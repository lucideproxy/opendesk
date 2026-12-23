import type { Machine } from "@dididesk/protocol";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { endSessions, removeMachine, renameMachine } from "../../api/machines.ts";
import { ConfirmDialog } from "../../components/confirm-dialog.tsx";
import { CopyField } from "../../components/copy-field.tsx";
import { FormDialog } from "../../components/form-dialog.tsx";
import { PendingButton } from "../../components/pending-button.tsx";
import { TextField } from "../../components/text-field.tsx";
import { formText } from "../../lib/form-text.ts";
import { useTask } from "../../lib/use-task.ts";
import { forgetMachine } from "../../sdk.ts";

type DialogProps = { machine: Machine; onClose: () => void; onDone: () => Promise<void> };

export function RenameDialog({ machine, onClose, onDone }: DialogProps) {
  const task = useTask();

  function submit(form: FormData) {
    const name = formText(form, "name").trim();
    if (!name) {
      task.fail("Give the machine a name.");
      return;
    }
    void task.run(async () => {
      await renameMachine(machine.id, name);
      await onDone();
      onClose();
    });
  }

  return (
    <FormDialog
      title="Rename machine"
      onSubmit={submit}
      onClose={onClose}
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

export function RemoveDialog(props: DialogProps & { userId: string }) {
  const { machine, userId, onClose, onDone } = props;
  return (
    <ConfirmDialog
      title={`Remove ${machine.name}?`}
      description="You'll have to pair it again to use it."
      action="Remove"
      onClose={onClose}
      onConfirm={async () => {
        await removeMachine(machine.id);
        await forgetMachine(userId, machine.id);
        await onDone();
      }}
    />
  );
}

export function DisconnectDialog({ machine, onClose }: Pick<DialogProps, "machine" | "onClose">) {
  return (
    <ConfirmDialog
      title={`Disconnect everyone from ${machine.name}?`}
      description="Running sessions end now. Nobody loses access."
      action="Disconnect"
      onClose={onClose}
      onConfirm={() => endSessions(machine.id)}
    />
  );
}

export function DetailsDialog({ machine, onClose }: Pick<DialogProps, "machine" | "onClose">) {
  return (
    <Dialog open onOpenChange={(open) => (open ? undefined : onClose())}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle className="pr-8 leading-snug wrap-anywhere">{machine.name}</DialogTitle>
        </DialogHeader>
        <CopyField label="Machine ID" value={machine.id} />
        <CopyField label="Host key" value={machine.hostKey} />
      </DialogContent>
    </Dialog>
  );
}
