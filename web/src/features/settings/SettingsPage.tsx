import { Shield, Router } from "lucide-react";
import type { Manager } from "../../app/useManager";
import { Panel } from "../../shared/ui";

export function SettingsPage({ m }: { m: Manager }) {
  const { data, t } = m;
  return (
    <>
      <Panel title={t.language}>
        <div className="tags">
          <button
            aria-pressed={m.lang === "en"}
            onClick={() => m.setLang("en")}
          >
            English
          </button>
          <button
            aria-pressed={m.lang === "ru"}
            onClick={() => m.setLang("ru")}
          >
            RU
          </button>
        </div>
      </Panel>
      <Panel
        title={
          <>
            <Router />
            RouterOS
          </>
        }
      >
        <p>{data.Demo ? t.demoNote : t.routerNote}</p>
        {data.Policies.map((p) => (
          <div className="line" key={p.ID}>
            <strong>{p.Name}</strong>
            <span>{p.Rule}</span>
            <span>{p.Table}</span>
          </div>
        ))}
      </Panel>
      <Panel
        title={
          <>
            <Shield />
            vpn-exclusions
          </>
        }
      >
        <p>{t.exclusionsNote}</p>
        <div className="tags">
          {data.Exclusions.length
            ? data.Exclusions.map((x) => <code key={x}>{x}</code>)
            : t.unknown}
        </div>
      </Panel>
    </>
  );
}
