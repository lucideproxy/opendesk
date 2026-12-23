import {
  type DidideskError,
  RemoteDesktop,
  type RemoteDesktopHandle,
  type SessionState,
} from "@dididesk/react";
import { useRef, useState } from "react";
import type { Access, Machine } from "../shared/api.ts";
import { fetchGrant } from "./api.ts";
import { describeState } from "./status.ts";

type DesktopProps = {
  didiDeskUrl: string;
  machine: Machine;
  access: Access;
  onClose: () => void;
};

export function Desktop({ didiDeskUrl, machine, access, onClose }: DesktopProps) {
  const desktop = useRef<RemoteDesktopHandle>(null);
  const [state, setState] = useState<SessionState>({ status: "connecting", route: null });
  const [refusal, setRefusal] = useState<string | null>(null);

  function explain(error: DidideskError) {
    if (error.code === "grant-failed" && error.cause instanceof Error) {
      setRefusal(error.cause.message);
    }
  }

  return (
    <section className="desktop" aria-label={machine.name}>
      <header>
        <strong>{machine.name}</strong>
        <span role="status">
          {describeState(state)}
          {refusal ? `: ${refusal}` : ""}
        </span>
        {state.status === "closed" ? (
          <button
            type="button"
            onClick={() => {
              setRefusal(null);
              desktop.current?.reconnect();
            }}
          >
            Connect again
          </button>
        ) : null}
        <button type="button" onClick={onClose}>
          Close
        </button>
      </header>
      <div className="screen">
        <RemoteDesktop
          ref={desktop}
          serverUrl={didiDeskUrl}
          machineId={machine.machineId}
          hostKey={machine.hostKey}
          getGrant={({ viewerKey }) => fetchGrant(machine.machineId, viewerKey, access)}
          viewOnly={access === "view"}
          onStateChange={setState}
          onError={explain}
        />
      </div>
    </section>
  );
}
