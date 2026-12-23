import { Panel } from "@dididesk/ui";
import type { ReactNode } from "react";

type Props = {
  id: string;
  title: string;
  line: ReactNode;
  children: ReactNode;
};

export function Card({ id, title, line, children }: Props) {
  return (
    <Panel id={id} className="card" aria-labelledby={`${id}-title`}>
      <header className="card-heading">
        <h2 id={`${id}-title`}>{title}</h2>
        <p>{line}</p>
      </header>
      {children}
    </Panel>
  );
}
