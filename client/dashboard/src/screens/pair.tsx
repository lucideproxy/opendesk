import type { HostSignIn } from "@opendesk/client/pairing";
import { useEffect, useEffectEvent, useRef, useState } from "react";
import { Button, buttonVariants } from "@/components/ui/button";
import { CopyField } from "../components/copy-field.tsx";
import { FingerprintField } from "../components/fingerprint-field.tsx";
import { HostDownloads } from "../components/host-downloads.tsx";
import { Link } from "../components/link.tsx";
import { ErrorNotice, Loading } from "../components/notice.tsx";
import { CenteredCard, CenteredPage } from "../components/page.tsx";
import { PendingButton } from "../components/pending-button.tsx";
import { takeHostLogin } from "../lib/pairing-link.ts";
import { HOME, navigate } from "../lib/router.ts";
import { useTask } from "../lib/use-task.ts";
import { addComputer, type Login, type Pairing, previewHost } from "../sdk.ts";

type Props = {
  login: Login;
  email: string;
  fragment: string;
  clearLogin: () => void;
  onPaired: () => void;
};

export function Pair({ login, email, fragment, clearLogin, onPaired }: Props) {
  const [pending, setPending] = useState<HostSignIn>();
  const [added, setAdded] = useState<Pairing>();
  const task = useTask();
  const started = useRef(false);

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

  function approve(request: HostSignIn) {
    void task.run(async () => {
      const result = await addComputer(login, request);
      setAdded(result);
      setPending(undefined);
      clearLogin();
      onPaired();
    });
  }

  if (added) {
    return (
      <CenteredPage>
        <CenteredCard
          focusTitle
          scene="doorway"
          title={`${added.machine.name} is ready`}
          description={`Sign in as ${email} on another device to connect.`}
        >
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
  if (pending) {
    return (
      <CenteredPage>
        <CenteredCard
          focusTitle
          scene="pointer"
          title={`Add ${pending.machine.name}?`}
          description={`Devices signed in as ${email} will be able to view and control this computer. Only continue if you started sign-in on it.`}
        >
          {task.error ? <ErrorNotice message={task.error} /> : null}
          <div className="grid grid-cols-2 gap-2">
            <Button variant="outline" disabled={task.pending} onClick={cancel}>
              Cancel
            </Button>
            <PendingButton pending={task.pending} onClick={() => approve(pending)}>
              Add computer
            </PendingButton>
          </div>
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
