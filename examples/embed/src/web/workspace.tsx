import { useEffect, useState } from "react";
import type { Access, Account, Machine } from "../shared/api.ts";
import { ApiError, listMachines, logOut } from "./api.ts";
import { Desktop } from "./desktop.tsx";
import { failureText } from "./failure-text.ts";
import { LoadFailure } from "./load-failure.tsx";
import { MachineList } from "./machine-list.tsx";
import { PairForm } from "./pair-form.tsx";
import { useTask } from "./use-task.ts";

type Viewing = { machine: Machine; access: Access };

export function Workspace({ account, onSignedOut }: { account: Account; onSignedOut: () => void }) {
  const [machines, setMachines] = useState<Machine[] | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const [viewing, setViewing] = useState<Viewing | null>(null);
  const [version, setVersion] = useState(0);
  const task = useTask();
  const paid = account.plan === "paid";
  const reload = () => setVersion((current) => current + 1);

  useEffect(() => {
    let abandoned = false;
    listMachines()
      .then((list) => {
        if (abandoned) return;
        setMachines(list);
        setFailure(null);
      })
      .catch((error: unknown) => {
        if (abandoned) return;
        if (error instanceof ApiError && error.status === 401) onSignedOut();
        else setFailure(failureText(error));
      });
    return () => {
      abandoned = true;
    };
  }, [version, onSignedOut]);

  if (viewing) {
    return (
      <Desktop openDeskUrl={account.openDeskUrl} {...viewing} onClose={() => setViewing(null)} />
    );
  }

  return (
    <main>
      <header>
        <h1>Your computers</h1>
        <button
          type="button"
          onClick={() =>
            task.run(async () => {
              await logOut();
              onSignedOut();
            })
          }
        >
          Sign out {account.name}
        </button>
      </header>
      {paid ? null : <p role="note">Your plan does not include remote access.</p>}
      {failure ? <LoadFailure message={failure} onRetry={reload} /> : null}
      {machines ? (
        <MachineList
          machines={machines}
          canConnect={paid}
          onConnect={(machine, access) => setViewing({ machine, access })}
          onRemoved={reload}
        />
      ) : null}
      {machines || failure ? null : <p>Loading</p>}
      {paid ? <PairForm onPaired={reload} /> : null}
    </main>
  );
}
