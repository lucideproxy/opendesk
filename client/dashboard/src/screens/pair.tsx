import type { HostSignIn } from "@opendesk/client/pairing";
import type { Machine } from "@opendesk/protocol";
import { useEffect, useEffectEvent, useRef, useState } from "react";
import { Button, buttonVariants } from "@/components/ui/button";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select.tsx";
import { replaceOfflineMachine } from "../api/machines.ts";
import { CopyField } from "../components/copy-field.tsx";
import { FingerprintField } from "../components/fingerprint-field.tsx";
import { HostDownloads } from "../components/host-downloads.tsx";
import { Link } from "../components/link.tsx";
import { ErrorNotice, Loading } from "../components/notice.tsx";
import { CenteredCard, CenteredPage } from "../components/page.tsx";
import { PendingButton } from "../components/pending-button.tsx";
import { formatAgo } from "../lib/format.ts";
import { hardware } from "../lib/hardware.ts";
import { takeHostLogin } from "../lib/pairing-link.ts";
import { HOME, navigate } from "../lib/router.ts";
import { useTask } from "../lib/use-task.ts";
import { addComputer, type Login, type Pairing, previewHost } from "../sdk.ts";

type Props = {
  machines: Machine[] | undefined;
  login: Login;
  email: string;
  fragment: string;
  clearLogin: () => void;
  onPaired: () => void;
};

export function Pair({ login, email, fragment, clearLogin, onPaired, machines }: Props) {
  const [pending, setPending] = useState<HostSignIn>();
  const [added, setAdded] = useState<Pairing>();
  const task = useTask();
  const started = useRef(false);
  const replacing = useRef<AbortController | null>(null);
  const [replacement, setReplacement] = useState<"waiting" | "done" | Machine>();
  useEffect(() => () => replacing.current?.abort(), []);

  const [canRetry, setCanRetry] = useState(false);
  function loadComputer() {
    if (!fragment) return;
    void task.run(async () => {
      setCanRetry(false);
      setPending(await previewHost(login.userId, fragment, () => setCanRetry(true)));
    });
  }
  const preview = useEffectEvent(loadComputer);

  useEffect(() => {
    if (started.current) return;
    started.current = true;
    takeHostLogin();
    preview();
  }, []);

  function cancel() {
    clearLogin();
    navigate(HOME, { replace: true });
  }

  async function finishReplacement(result: Pairing, previous: Machine, signal: AbortSignal) {
    setReplacement("waiting");
    const done = await replaceOfflineMachine(login.userId, previous, result.machine, signal).catch(
      () => false,
    );
    if (signal.aborted) return;
    setReplacement(done ? "done" : previous);
    onPaired();
  }

  function approve(request: HostSignIn, previous?: Machine) {
    void task.run(async () => {
      const controller = new AbortController();
      replacing.current = controller;
      const result = await addComputer(login, request);
      setAdded(result);
      setPending(undefined);
      clearLogin();
      if (previous) await finishReplacement(result, previous, controller.signal);
      else onPaired();
    });
  }

  if (added) {
    if (replacement === "waiting") {
      return (
        <CenteredPage>
          <div role="status" className="text-center">
            <Loading label="Waiting for the new installation to connect" />
            Waiting for the new installation to connect…
          </div>
        </CenteredPage>
      );
    }
    const retry =
      typeof replacement === "object" &&
      machines?.find(
        (machine) =>
          machine.id === replacement.id &&
          machine.hostKey === replacement.hostKey &&
          !machine.online,
      );
    return (
      <CenteredPage>
        <CenteredCard
          focusTitle
          scene="doorway"
          title={`${added.machine.name} is ready`}
          description={`Sign in as ${email} on another device to connect.`}
        >
          {replacement === "done" ? <p role="status">The old offline entry was removed.</p> : null}
          {typeof replacement === "object" ? (
            <>
              <ErrorNotice message="This computer was added. We couldn't confirm removal of the old entry. Review it before trying again." />
              {retry ? (
                <div className="grid gap-2 text-sm wrap-anywhere">
                  <p>{entryLabel(retry)}</p>
                  <Button
                    variant="outline"
                    onClick={() => {
                      const controller = new AbortController();
                      replacing.current = controller;
                      void finishReplacement(added, retry, controller.signal);
                    }}
                  >
                    Try replacement again
                  </Button>
                </div>
              ) : null}
            </>
          ) : null}
          <Link href={`/connect/${added.machine.machineId}`} className={buttonVariants()}>
            Connect
          </Link>
          <Link href={HOME} className={buttonVariants({ variant: "outline" })}>
            Go to my computers
          </Link>
          <details>
            <summary>Verify this browser</summary>
            <FingerprintField fingerprint={added.fingerprint} />
          </details>
        </CenteredCard>
      </CenteredPage>
    );
  }
  if (pending && machines) {
    return (
      <CenteredPage>
        <CenteredCard
          focusTitle
          scene="pointer"
          title={`Add ${pending.machine.name}?`}
          description={`Devices signed in as ${email} will be able to view and control this computer. Only continue if you started sign-in on it.`}
        >
          {task.error ? <ErrorNotice message={task.error} /> : null}
          <Approval
            choices={machines.filter(
              (machine) =>
                !machine.online &&
                machine.platform === pending.machine.platform &&
                machine.id !== pending.machine.machineId,
            )}
            name={pending.machine.name}
            busy={task.pending}
            cancel={cancel}
            approve={(previous) => approve(pending, previous)}
          />
        </CenteredCard>
      </CenteredPage>
    );
  }
  if (fragment && !task.error) {
    return (
      <CenteredPage>
        <Loading label="Verifying this computer" />
      </CenteredPage>
    );
  }
  return (
    <CenteredPage>
      <CenteredCard
        scene="pointer"
        title="Add a computer"
        description={`Install the host app on the computer you want to control. Choose Sign In and use ${email}. If the app asks for a server, use this address.`}
      >
        {task.error ? <ErrorNotice message={task.error} /> : null}
        {canRetry ? <Button onClick={loadComputer}>Try again</Button> : <HostDownloads />}
        <CopyField label="Server address" value={window.location.origin} />
        <Button variant="outline" onClick={cancel}>
          Back to my computers
        </Button>
      </CenteredCard>
    </CenteredPage>
  );
}

function entryLabel(machine: Machine) {
  const seen = machine.lastSeenAt === null ? "Never online" : formatAgo(machine.lastSeenAt);
  return [machine.name, hardware(machine).label, seen, machine.id.slice(-6)].join(" · ");
}

function Approval({
  choices,
  name,
  busy,
  cancel,
  approve,
}: {
  choices: Machine[];
  name: string;
  busy: boolean;
  cancel: () => void;
  approve: (previous?: Machine) => void;
}) {
  const [selection, setSelection] = useState<Machine>();
  const matches = choices.filter((machine) => machine.name === name);
  const previous = choices.find(
    (machine) =>
      machine.id === selection?.id &&
      machine.hostKey === selection.hostKey &&
      machine.name === selection.name &&
      machine.lastSeenAt === selection.lastSeenAt,
  );
  return (
    <>
      {choices.length ? (
        <details open={matches.length > 0 || !!selection} className="text-sm">
          <summary className="cursor-pointer font-medium">
            {matches.length ? "An offline computer has this name" : "Reinstalled this computer?"}
          </summary>
          <p className="mt-2 text-muted-foreground">
            If this is the same computer, replace its old entry once the new installation connects.
          </p>
          <NativeSelect
            className="my-2 w-full min-w-0"
            aria-label="Offline computer to replace"
            value={previous?.id ?? ""}
            onChange={(event) =>
              setSelection(choices.find((machine) => machine.id === event.currentTarget.value))
            }
            disabled={busy}
          >
            <NativeSelectOption value="">Choose an offline computer</NativeSelectOption>
            {choices.map((machine) => (
              <NativeSelectOption key={machine.id} value={machine.id}>
                {entryLabel(machine)}
              </NativeSelectOption>
            ))}
          </NativeSelect>
          <Button
            className="w-full"
            variant="outline"
            disabled={busy || !previous}
            onClick={() => previous && approve(previous)}
          >
            <span className="truncate">
              {previous ? `Replace ${previous.name}` : "Replace offline entry"}
            </span>
          </Button>
        </details>
      ) : null}
      <div className="grid grid-cols-2 gap-2">
        <Button variant="outline" disabled={busy} onClick={cancel}>
          Cancel
        </Button>
        <PendingButton pending={busy} onClick={() => approve()}>
          {matches.length ? "Keep both" : "Add computer"}
        </PendingButton>
      </div>
    </>
  );
}
