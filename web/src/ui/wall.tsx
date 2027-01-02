import { type ReactNode, useId } from "react";

/** Rows of bricks behind the windows. */
export function Bricks() {
  const id = useId();
  return (
    <svg className="bricks" aria-hidden="true">
      <defs>
        <pattern id={id} width="150" height="120" patternUnits="userSpaceOnUse">
          <path d="M0 .5H150M0 60.5H150M30.5 0V60M105.5 60V120" stroke="var(--night-line)" fill="none" />
        </pattern>
      </defs>
      <rect width="100%" height="100%" fill={`url(#${id})`} />
    </svg>
  );
}

export type Look = "lit" | "ready" | "weak" | "closed" | "waiting" | "unknown";

export function Window({ name, look, state, detail }: { name: ReactNode; look: Look; state: string; detail?: ReactNode }) {
  return (
    <li className={`window ${look}`}>
      <div className={`pane ${look}`} aria-hidden="true" />
      <strong dir="auto">{name}</strong>
      <span className={`state ${look}`}>{state}</span>
      {detail && <small>{detail}</small>}
    </li>
  );
}

export function Wall({ title, action, children, after }: { title: string; action?: ReactNode; children: ReactNode; after?: ReactNode }) {
  return (
    <section className="wall">
      <Bricks />
      <div className="row spread">
        <h2>{title}</h2>
        {action}
      </div>
      <ul className="windows">{children}</ul>
      {after}
    </section>
  );
}

/** A dark wall with windows, for the pages before the panel. */
export function DarkWall({ looks, children }: { looks: Look[]; children: ReactNode }) {
  return (
    <aside>
      <Bricks />
      <div className="lamps" aria-hidden="true">
        {looks.map((look) => (
          <div key={look} className={`pane ${look}`} />
        ))}
      </div>
      <p>{children}</p>
    </aside>
  );
}
