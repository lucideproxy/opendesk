import { buttonVariants } from "@/components/ui/button";
import { auth, requireSuccess } from "../api/auth.ts";
import { Link } from "../components/link.tsx";
import { ErrorNotice } from "../components/notice.tsx";
import { CenteredCard } from "../components/page.tsx";
import { PendingButton } from "../components/pending-button.tsx";
import { UserFacingError } from "../lib/errors.ts";
import { HOME } from "../lib/router.ts";
import { useLinkToken } from "../lib/use-link-token.ts";
import { useTask } from "../lib/use-task.ts";

const LINK_ENDED = "This link no longer works. Sign in to get a new one.";
const ENDED_CODES = ["INVALID_TOKEN", "TOKEN_EXPIRED"];

async function confirmEmail(token: string): Promise<void> {
  const result = await auth.$fetch<unknown, { code?: string }>("/verify-email", {
    method: "POST",
    body: { token },
  });
  if (ENDED_CODES.includes(result.error?.code ?? "")) throw new UserFacingError(LINK_ENDED);
  requireSuccess(result);
}

export function VerifyEmail({ onConfirmed }: { onConfirmed: () => Promise<void> }) {
  const token = useLinkToken();
  const task = useTask();
  const problem = token ? task.error : LINK_ENDED;

  function confirm() {
    void task.run(async () => {
      await confirmEmail(token);
      await onConfirmed();
    });
  }

  return (
    <CenteredCard scene="desk" title="Confirm your email">
      {problem ? (
        <>
          <ErrorNotice message={problem} />
          <Link href={HOME} className={buttonVariants()}>
            Sign in
          </Link>
        </>
      ) : (
        <PendingButton pending={task.pending} onClick={confirm}>
          Confirm
        </PendingButton>
      )}
    </CenteredCard>
  );
}
