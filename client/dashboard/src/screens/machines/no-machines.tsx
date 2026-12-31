import { HostDownloads } from "../../components/host-downloads.tsx";
import { buttonVariants } from "@/components/ui/button";
import { CopyField } from "../../components/copy-field.tsx";
import { Link } from "../../components/link.tsx";
import { CenteredCard } from "../../components/page.tsx";

export function NoMachines({ focusTitle }: { focusTitle: boolean }) {
  return (
    <CenteredCard
      scene="desk"
      title="No machines yet"
      focusTitle={focusTitle}
      description="Install OpenDesk on a computer. Choose Sign In in the app, then confirm that computer in your browser. If the app asks for a server, use this address."
    >
      <HostDownloads />
      <CopyField label="Server address" value={window.location.origin} />
      <Link href="/pair" className={buttonVariants()}>
        Pair a machine
      </Link>
    </CenteredCard>
  );
}
