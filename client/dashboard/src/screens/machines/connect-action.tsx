import type { Machine } from "@opendesk/protocol";
import { Button, buttonVariants } from "@/components/ui/button";
import { Link } from "../../components/link.tsx";

export function ConnectAction({ machine }: { machine: Machine }) {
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
