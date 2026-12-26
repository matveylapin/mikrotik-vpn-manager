import { useEffect, useState } from "react";
import { request } from "../../shared/api";
import type { Messages } from "../../i18n";

type Progress = {
  Policy: string;
  Phase: "checking" | "removing" | "adding" | "verifying" | "switching";
  Done: number;
  Total: number;
  SecondsLeft: number;
};

export function ApplyProgress({ policy, t }: { policy: string; t: Messages }) {
  const [status, setStatus] = useState<Progress>();
  const [offline, setOffline] = useState(false);

  useEffect(() => {
    let stopped = false;
    let timer: number;

    async function poll() {
      try {
        const next = await request<Progress>("progress");

        if (stopped) return;

        setOffline(false);

        if (next.Policy === policy) setStatus(next);
      } catch {
        if (!stopped) setOffline(true);
      }

      if (!stopped) timer = window.setTimeout(poll, 750);
    }

    void poll();

    return () => {
      stopped = true;
      window.clearTimeout(timer);
    };
  }, [policy]);

  const total = status?.Total ?? 0;
  const done = status?.Done ?? 0;
  const seconds = status?.SecondsLeft ?? 0;
  const label = t[status?.Phase ?? "checking"];

  return (
    <div className="apply-progress">
      <div>
        <span role="status">{label}</span>
        {total > 0 && <strong>{Math.floor((done / total) * 100)}%</strong>}
      </div>
      <progress aria-label={label} max={total || 1} value={total ? done : undefined} />
      <div>
        {total > 0 && <small>{done} / {total} {t.operations}</small>}
        {offline ? (
          <small>{t.progressOffline}</small>
        ) : seconds > 0 && (
          <small>~{Math.floor(seconds / 60)}:{String(seconds % 60).padStart(2, "0")}</small>
        )}
      </div>
    </div>
  );
}
