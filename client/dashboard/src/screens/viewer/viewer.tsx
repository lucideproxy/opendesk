import type { Route } from "@dididesk/react";
import { useCallback } from "react";
import { Button, buttonVariants } from "@/components/ui/button";
import { listMachines } from "../../api/machines.ts";
import { Link } from "../../components/link.tsx";
import { Loading } from "../../components/notice.tsx";
import { CenteredCard, Standalone } from "../../components/page.tsx";
import { HOME } from "../../lib/router.ts";
import { useResource } from "../../lib/use-resource.ts";
import { viewerCredentials } from "../../sdk.ts";
import { RemoteSession } from "./remote-session.tsx";

type ViewerProps = { machineId: string; userId: string; routes: readonly Route[] };

export function Viewer({ machineId, userId, routes }: ViewerProps) {
  const load = useCallback(async () => {
    const [machines, credentials] = await Promise.all([
      listMachines(),
      viewerCredentials(userId, machineId),
    ]);
    return { machine: machines.find((entry) => entry.id === machineId), credentials };
  }, [machineId, userId]);
  const { data, error, reload } = useResource(load);

  if (data?.machine && data.credentials) {
    return <RemoteSession machine={data.machine} credentials={data.credentials} routes={routes} />;
  }

  return (
    <Standalone>
      {error ? (
        <CenteredCard scene="horizon" title="Can't open this machine" description={error}>
          <Button onClick={() => void reload()}>Try again</Button>
        </CenteredCard>
      ) : null}
      {!data && !error ? <Loading label="Loading" /> : null}
      {data && !data.machine ? (
        <CenteredCard scene="horizon" title="That machine isn't in your account">
          <Link href={HOME} className={buttonVariants()}>
            Back to machines
          </Link>
        </CenteredCard>
      ) : null}
      {data?.machine && !data.credentials ? (
        <CenteredCard
          scene="horizon"
          title="Authorize this browser first"
          description={`${data.machine.name} doesn't trust it yet.`}
        >
          <div className="grid gap-2">
            <Link href={`/authorize/${machineId}`} className={buttonVariants()}>
              Authorize this browser
            </Link>
            <Link href={HOME} className={buttonVariants({ variant: "outline" })}>
              Back to machines
            </Link>
          </div>
        </CenteredCard>
      ) : null}
    </Standalone>
  );
}
