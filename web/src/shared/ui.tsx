import { useEffect, useRef, type ReactNode } from "react";
import { ArrowRight, Globe2, Waypoints, X, AlertTriangle } from "lucide-react";
import type { Policy } from "./model";
import type { Messages } from "../i18n";

export const modes = {
  direct: ArrowRight,
  split: Waypoints,
  full: Globe2,
  unknown: AlertTriangle,
};

export function Badge({ p, t }: { p: Policy; t: Messages }) {
  const Icon = modes[p.Mode];
  return (
    <span className={"badge " + p.Mode}>
      <Icon />
      {t[p.Mode]}
    </span>
  );
}

export function Panel({
  title,
  children,
  action,
}: {
  title: ReactNode;
  children: ReactNode;
  action?: ReactNode;
}) {
  return (
    <section className="panel">
      <header>
        <h2>{title}</h2>
        {action}
      </header>
      {children}
    </section>
  );
}

export function Modal({
  title,
  children,
  close,
  t,
  busy,
}: {
  title: string;
  children: ReactNode;
  close: () => void;
  t: Messages;
  busy: boolean;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    ref.current?.showModal();
  }, []);

  return (
    <dialog
      aria-label={title}
      ref={ref}
      onCancel={(e) => {
        e.preventDefault();
        if (!busy) close();
      }}
    >
      <header>
        <h2>{title}</h2>
        <button disabled={busy} aria-label={t.close} onClick={close}>
          <X />
        </button>
      </header>
      {children}
    </dialog>
  );
}
