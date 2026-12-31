import { HostDownloads } from "../components/host-downloads.tsx";
import { PAIRING_CODE_LENGTH } from "@opendesk/protocol";
import { type SyntheticEvent, useEffect, useEffectEvent, useRef, useState } from "react";
import { Button, buttonVariants } from "@/components/ui/button";
import { CodeField } from "../components/code-field.tsx";
import { FingerprintField } from "../components/fingerprint-field.tsx";
import { Link } from "../components/link.tsx";
import { ErrorNotice } from "../components/notice.tsx";
import { CenteredCard, CenteredPage } from "../components/page.tsx";
import { PendingButton } from "../components/pending-button.tsx";
import { codeProblem, formatCodeInput } from "../lib/code-input.ts";
import { forgetPairingCode } from "../lib/pairing-link.ts";
import { useTask } from "../lib/use-task.ts";
import {
  type Login,
  type PairedMachine,
  type Pairing,
  pairMachine,
  previewPairing,
} from "../sdk.ts";

type Step =
  { name: "enter" } | { name: "confirm"; machine: PairedMachine } | ({ name: "done" } & Pairing);

function codeFromFragment(): string {
  const fragment = window.location.hash.slice(1);
  return formatCodeInput(fragment, fragment.length).value;
}

export function Pair({ login, onPaired }: { login: Login; onPaired: () => void }) {
  const [code, setCode] = useState(codeFromFragment);
  const [step, setStep] = useState<Step>({ name: "enter" });
  const task = useTask();
  const openedFromLink = useRef(false);

  function find(value: string) {
    const problem = codeProblem(value, PAIRING_CODE_LENGTH);
    if (problem) {
      task.fail(problem);
      return;
    }
    void task.run(async () => {
      setStep({ name: "confirm", machine: await previewPairing(value) });
    });
  }

  function submit(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    find(code);
  }

  function pair() {
    void task.run(async () => {
      const pairing = await pairMachine(login, code);
      setStep({ name: "done", ...pairing });
      onPaired();
    });
  }

  const findFromLink = useEffectEvent(() => {
    if (code) find(code);
  });

  useEffect(() => {
    forgetPairingCode();
    if (window.location.hash) {
      window.history.replaceState(null, "", window.location.pathname);
    }
    if (openedFromLink.current) return;
    openedFromLink.current = true;
    findFromLink();
  }, []);

  if (step.name === "done") {
    return (
      <CenteredPage>
        <CenteredCard
          focusTitle
          scene="doorway"
          title={`${step.machine.name} is paired`}
          description="Sign in on any browser or phone to connect."
        >
          <FingerprintField fingerprint={step.fingerprint} />
          <Link href={`/connect/${step.machine.machineId}`} className={buttonVariants()}>
            Connect
          </Link>
        </CenteredCard>
      </CenteredPage>
    );
  }

  if (step.name === "confirm") {
    return (
      <CenteredPage>
        <CenteredCard
          focusTitle
          scene="pointer"
          title={`Pair ${step.machine.name}?`}
          description="Continue only if this is your computer."
        >
          {task.error ? <ErrorNotice message={task.error} /> : null}
          <div className="grid grid-cols-2 gap-2">
            <Button
              variant="outline"
              onClick={() => {
                task.fail(null);
                setStep({ name: "enter" });
              }}
            >
              Cancel
            </Button>
            <PendingButton pending={task.pending} onClick={pair}>
              Pair
            </PendingButton>
          </div>
        </CenteredCard>
      </CenteredPage>
    );
  }

  return (
    <CenteredPage>
      <CenteredCard
        scene="pointer"
        title="Pair a machine"
        description="On that computer, choose Sign In in the OpenDesk app to skip typing. On another device, enter the code shown in the app."
      >
        <HostDownloads />
        <form className="grid gap-4" onSubmit={submit} noValidate>
          <CodeField
            label="Pairing code"
            placeholder="XXXXX-XXXXX-XXXXX-XXXXX"
            value={code}
            error={task.error}
            onChange={(value) => {
              setCode(value);
              task.fail(null);
            }}
          />
          <PendingButton type="submit" pending={task.pending}>
            Continue
          </PendingButton>
        </form>
      </CenteredCard>
    </CenteredPage>
  );
}
