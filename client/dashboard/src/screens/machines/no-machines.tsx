import { HostDownloads } from "../../components/host-downloads.tsx";
import { buttonVariants } from "@/components/ui/button";
import { CopyField } from "../../components/copy-field.tsx";
import { useBrandName } from "../../lib/branding.tsx";
import { Link } from "../../components/link.tsx";
import { CenteredCard } from "../../components/page.tsx";

export function NoMachines({ focusTitle }: { focusTitle: boolean }) {
  const name = useBrandName();
  return (
    <CenteredCard
      scene="desk"
      title="No machines yet"
      focusTitle={focusTitle}
      description={`Install ${name} on a computer. Choose Sign In in the app, then confirm that computer in your browser. If the app asks for a server, use this address.`}
    >
      <HostDownloads />
      <CopyField label="Server address" value={window.location.origin} />
      <Link href="/add" className={buttonVariants()}>
        Add a computer
      </Link>
    </CenteredCard>
  );
}
