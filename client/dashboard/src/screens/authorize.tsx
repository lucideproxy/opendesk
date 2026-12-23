import { type Machine, RECOVERY_CODE_LENGTH } from "@dididesk/protocol";
import { type SyntheticEvent, useState } from "react";
import { buttonVariants } from "@/components/ui/button";
import { CodeField } from "../components/code-field.tsx";
import { FingerprintField } from "../components/fingerprint-field.tsx";
import { Link } from "../components/link.tsx";
import { ErrorNotice, Loading } from "../components/notice.tsx";
import { CenteredCard, CenteredPage } from "../components/page.tsx";
import { PendingButton } from "../components/pending-button.tsx";
import { codeProblem } from "../lib/code-input.ts";
import { useMachines } from "../lib/machines.tsx";
import { HOME } from "../lib/router.ts";
import { useTask } from "../lib/use-task.ts";
import { authorizeBrowser } from "../sdk.ts";

function RecoveryForm({ machine, userId }: { machine: Machine; userId: string }) {
  const [code, setCode] = useState("");
  const [fingerprint, setFingerprint] = useState<string | null>(null);
  const task = useTask();
  const { reload } = useMachines();

  function submit(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    const problem = codeProblem(code, RECOVERY_CODE_LENGTH);
    if (problem) {
      task.fail(problem);
      return;
    }
    void task.run(async () => {
      setFingerprint(await authorizeBrowser(userId, machine, code));
      await reload();
    });
  }

  if (fingerprint) {
    return (
      <CenteredCard
        focusTitle
        scene="doorway"
        seed={machine.id}
        title="Browser authorized"
        description={`This browser can now connect to ${machine.name}.`}
      >
        <FingerprintField fingerprint={fingerprint} />
        <Link href={`/connect/${machine.id}`} className={buttonVariants()}>
          Connect
        </Link>
      </CenteredCard>
    );
  }

  return (
    <CenteredCard
      scene="doorway"
      seed={machine.id}
      title="Authorize this browser"
      description={`Enter the recovery code you saved when you paired ${machine.name}. The Mac has to be on.`}
    >
      <form className="grid gap-4" onSubmit={submit} noValidate>
        <CodeField
          label="Recovery code"
          placeholder="XXXXX-XXXXX-XXXXX-XXXXX-XXXXX-X"
          value={code}
          error={task.error}
          onChange={(value) => {
            setCode(value);
            task.fail(null);
          }}
        />
        <PendingButton type="submit" pending={task.pending}>
          Authorize
        </PendingButton>
      </form>
    </CenteredCard>
  );
}

export function Authorize({ machineId, userId }: { machineId: string; userId: string }) {
  const { data, error } = useMachines();
  const machine = data?.machines.find((entry) => entry.id === machineId);

  return (
    <CenteredPage>
      {error ? (
        <div className="w-full max-w-sm">
          <ErrorNotice message={error} />
        </div>
      ) : null}
      {!data && !error ? <Loading label="Loading" /> : null}
      {data && !machine ? (
        <CenteredCard scene="horizon" title="That machine isn't in your account">
          <Link href={HOME} className={buttonVariants()}>
            Go to your machines
          </Link>
        </CenteredCard>
      ) : null}
      {machine ? <RecoveryForm machine={machine} userId={userId} /> : null}
    </CenteredPage>
  );
}
