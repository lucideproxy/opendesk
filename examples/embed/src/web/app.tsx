import { useCallback, useEffect, useState } from "react";
import type { Account } from "../shared/api.ts";
import { loadAccount } from "./api.ts";
import { failureText } from "./failure-text.ts";
import { LoadFailure } from "./load-failure.tsx";
import { LoginForm } from "./login-form.tsx";
import { Workspace } from "./workspace.tsx";

export function App() {
  const [account, setAccount] = useState<Account | null | "loading">("loading");
  const [failure, setFailure] = useState<string | null>(null);
  const [version, setVersion] = useState(0);
  const reload = useCallback(() => setVersion((current) => current + 1), []);

  useEffect(() => {
    let abandoned = false;
    loadAccount()
      .then((loaded) => {
        if (abandoned) return;
        setAccount(loaded);
        setFailure(null);
      })
      .catch((error: unknown) => {
        if (!abandoned) setFailure(failureText(error));
      });
    return () => {
      abandoned = true;
    };
  }, [version]);

  if (failure) return <LoadFailure message={failure} onRetry={reload} />;
  if (account === "loading") return <p>Loading</p>;
  if (!account) return <LoginForm onSignedIn={reload} />;
  return <Workspace account={account} onSignedOut={reload} />;
}
