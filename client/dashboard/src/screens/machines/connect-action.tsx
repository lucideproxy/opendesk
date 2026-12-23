import type { Machine } from "@dididesk/protocol";
import { Button, buttonVariants } from "@/components/ui/button";
import { Link } from "../../components/link.tsx";

export function ConnectAction({ machine, authorized }: { machine: Machine; authorized: boolean }) {
  if (!authorized) {
    return (
      <Link
        href={`/authorize/${machine.id}`}
        className={buttonVariants({ variant: "outline" })}
        aria-label={`Authorize this browser for ${machine.name}`}
      >
        Authorize
      </Link>
    );
  }
  if (!machine.online) {
    return <Button disabled>Connect</Button>;
  }
  return (
    <Link
      href={`/connect/${machine.id}`}
      className={buttonVariants()}
      aria-label={`Connect to ${machine.name}`}
    >
      Connect
    </Link>
  );
}
