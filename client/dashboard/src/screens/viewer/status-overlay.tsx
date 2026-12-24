import { Button, buttonVariants } from "@/components/ui/button";
import { Link } from "../../components/link.tsx";
import { ErrorNotice } from "../../components/notice.tsx";
import { CenteredCard } from "../../components/page.tsx";
import { PendingButton } from "../../components/pending-button.tsx";
import { HOME } from "../../lib/router.ts";
import { useTask } from "../../lib/use-task.ts";
import { RouteList, type RouteListProps } from "./route-list.tsx";
import type { StatusCopy } from "./status-copy.ts";

type StatusOverlayProps = RouteListProps & {
  copy: StatusCopy;
  machineId: string;
  onRetry: () => void;
  onSignOut: () => Promise<void>;
};

export function StatusOverlay(props: StatusOverlayProps) {
  const { copy, machineId, onRetry, onSignOut, ...routeList } = props;
  const signOut = useTask();

  return (
    <div
      role={copy.working ? "status" : "alert"}
      data-overlay
      className="absolute inset-0 z-10 grid place-items-center overflow-y-auto bg-background px-4 py-24"
    >
      <CenteredCard scene="doorway" seed={machineId} title={copy.title} description={copy.detail}>
        <RouteList {...routeList} />
        {signOut.error ? <ErrorNotice message={signOut.error} /> : null}
        <div className="grid gap-2">
          {copy.next === "retry" ? (
            <Button onClick={onRetry}>{copy.retryLabel ?? "Try again"}</Button>
          ) : null}
          {copy.next === "reload" ? (
            <Button onClick={() => window.location.reload()}>Reload page</Button>
          ) : null}
          {copy.next === "sign-in" ? (
            <PendingButton pending={signOut.pending} onClick={() => void signOut.run(onSignOut)}>
              Sign in again
            </PendingButton>
          ) : null}
          <Link href={HOME} className={buttonVariants({ variant: "outline" })}>
            {copy.working ? "Cancel" : "Back to machines"}
          </Link>
        </div>
      </CenteredCard>
    </div>
  );
}
