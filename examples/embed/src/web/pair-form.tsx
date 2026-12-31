import type { SyntheticEvent } from "react";
import { addMachine } from "./api.ts";
import { formText } from "./form-text.ts";
import { useTask } from "./use-task.ts";

export function PairForm({ onPaired }: { onPaired: () => void }) {
  const task = useTask();

  function submit(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    task.run(async () => {
      await addMachine(formText(new FormData(form), "code"));
      form.reset();
      onPaired();
    });
  }

  return (
    <form className="card" onSubmit={submit}>
      <h2>Add a computer</h2>
      <p>
        Run <code>opendesk-host pair</code> with your project server and a separate settings folder.
        Keep the code private.
      </p>
      <label>
        Project code from the host CLI
        <input name="code" autoComplete="off" spellCheck={false} required />
      </label>
      {task.error ? <p role="alert">{task.error}</p> : null}
      <button type="submit" disabled={task.pending}>
        Pair
      </button>
    </form>
  );
}
