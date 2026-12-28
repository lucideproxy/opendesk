import type { ComponentProps } from "react";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { useTask } from "../lib/use-task.ts";
import { ErrorNotice } from "./notice.tsx";
import { PendingButton } from "./pending-button.tsx";

type ConfirmDialogProps = {
  title: string;
  description: string;
  action: string;
  onConfirm: () => Promise<void>;
  onClose: () => void;
  finalFocus?: ComponentProps<typeof AlertDialogContent>["finalFocus"];
};

export function ConfirmDialog(props: ConfirmDialogProps) {
  const { title, description, action, onConfirm, onClose, finalFocus } = props;
  const task = useTask();

  return (
    <AlertDialog open onOpenChange={(open) => (open || task.pending ? undefined : onClose())}>
      <AlertDialogContent finalFocus={finalFocus}>
        <AlertDialogHeader>
          <AlertDialogTitle className="wrap-anywhere">{title}</AlertDialogTitle>
          <AlertDialogDescription>{description}</AlertDialogDescription>
        </AlertDialogHeader>
        {task.error ? <ErrorNotice message={task.error} /> : null}
        <AlertDialogFooter>
          <AlertDialogCancel disabled={task.pending}>Cancel</AlertDialogCancel>
          <PendingButton
            variant="destructive"
            pending={task.pending}
            onClick={() =>
              void task.run(async () => {
                await onConfirm();
                onClose();
              })
            }
          >
            {action}
          </PendingButton>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
