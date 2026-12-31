import { Globe } from "lucide-react";
import { useCallback } from "react";
import { Button } from "@/components/ui/button";
import { listDevices, removeDevice } from "../../api/devices.ts";
import { ErrorNotice, Loading } from "../../components/notice.tsx";
import { useResource } from "../../lib/use-resource.ts";
import { keyFingerprint, type Login, registerBrowser } from "../../sdk.ts";
import { KeyList } from "./key-list.tsx";
import { Section } from "./section.tsx";

async function loadDevices(login: Login) {
  const own = await registerBrowser(login).catch(() => null);
  const devices = await listDevices(login.userId);
  return Promise.all(
    devices.map(async (device) => ({
      key: device.key,
      name: device.label,
      fingerprint: await keyFingerprint(device.key),
      createdAt: device.createdAt,
      current: device.key === own?.publicKey,
    })),
  );
}

type DevicesProps = { login: Login; onSignOut: () => Promise<void> };

export function Devices({ login, onSignOut }: DevicesProps) {
  const load = useCallback(() => loadDevices(login), [login]);
  const { data, error, reload } = useResource(load);

  return (
    <Section title="Signed-in devices">
      {error ? (
        <ErrorNotice
          message={error}
          action={
            <Button size="xs" variant="outline" onClick={() => void reload()}>
              Try again
            </Button>
          }
        />
      ) : null}
      {!data && !error ? <Loading label="Loading devices" /> : null}
      {data?.length ? (
        <KeyList
          entries={data}
          icon={Globe}
          removeWarning={(entry) =>
            entry.current
              ? "This signs you out here."
              : "It's signed out and loses access to your computers."
          }
          onRemove={async (entry) => {
            await removeDevice(entry.key, login.userId);
            await (entry.current ? onSignOut() : reload());
          }}
        />
      ) : null}
    </Section>
  );
}
