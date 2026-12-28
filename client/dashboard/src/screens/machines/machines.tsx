import type { Machine } from "@opendesk/protocol";
import { Plus } from "lucide-react";
import { useRef, useState } from "react";
import { Button, buttonVariants } from "@/components/ui/button";
import { Link } from "../../components/link.tsx";
import { ErrorNotice, Loading } from "../../components/notice.tsx";
import { CenteredPage, Page } from "../../components/page.tsx";
import { useMachines } from "../../lib/machines.tsx";
import { DetailsDialog, DisconnectDialog, RemoveDialog, RenameDialog } from "./machine-dialogs.tsx";
import { MachineCard, type MachineTask } from "./machine-card.tsx";
import { NoMachines } from "./no-machines.tsx";

type OpenTask = { task: MachineTask; machine: Machine };

function PairLink() {
  return (
    <Link href="/pair" className={buttonVariants({ variant: "outline" })}>
      <Plus aria-hidden="true" />
      Pair a machine
    </Link>
  );
}

export function Machines() {
  const { data: machines, error, reload } = useMachines();
  const [open, setOpen] = useState<OpenTask | null>(null);
  const [removed, setRemoved] = useState(false);
  const heading = useRef<HTMLHeadingElement>(null);
  const close = () => setOpen(null);

  if (machines?.length === 0 && !error) {
    return (
      <CenteredPage>
        <NoMachines focusTitle={removed} />
      </CenteredPage>
    );
  }

  return (
    <Page title="Machines" headingRef={heading} action={machines ? <PairLink /> : null}>
      {error ? (
        <ErrorNotice
          message={error}
          action={
            <Button size="xs" variant="outline" onClick={() => void reload()}>
              Try again
            </Button>
          }
        />
      ) : null}
      {!machines && !error ? <Loading label="Loading your machines" /> : null}
      {machines?.length ? (
        <ul className="grid grid-cols-1 gap-4 sm:has-[>:nth-child(2)]:grid-cols-2">
          {machines.map((machine) => (
            <MachineCard
              key={machine.id}
              machine={machine}
              onPick={(task) => setOpen({ task, machine })}
            />
          ))}
        </ul>
      ) : null}
      {open?.task === "details" ? <DetailsDialog machine={open.machine} onClose={close} /> : null}
      {open?.task === "disconnect" ? (
        <DisconnectDialog machine={open.machine} onClose={close} />
      ) : null}
      {open?.task === "rename" ? (
        <RenameDialog machine={open.machine} onClose={close} onDone={reload} />
      ) : null}
      {open?.task === "remove" ? (
        <RemoveDialog
          machine={open.machine}
          heading={heading}
          onClose={close}
          onDone={() => {
            setRemoved(true);
            return reload();
          }}
        />
      ) : null}
    </Page>
  );
}
