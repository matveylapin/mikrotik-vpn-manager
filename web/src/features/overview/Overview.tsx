import {
  ArrowUpRight,
  Router,
  MonitorSmartphone,
  Globe2,
  ShieldCheck,
  Plus,
  Network,
} from "lucide-react";
import type { Manager } from "../../app/useManager";
import { members } from "../../shared/model";
import { Badge, Panel } from "../../shared/ui";
import { localize } from "../../i18n";

export function Overview({ m }: { m: Manager }) {
  const { data, t, navigate } = m;
  const assigned = data.Devices.filter((d) => d.Policy);
  const routed = assigned.filter((d) =>
    data.Policies.some(
      (p) => p.ID === d.Policy && (p.Mode === "split" || p.Mode === "full"),
    ),
  );
  const split = data.Policies.filter((p) => p.Mode === "split").length;

  return (
    <>
      <div className="map">
        <div className="node">
          <MonitorSmartphone />
          <strong>
            {t.devices} / {data.Devices.length}
          </strong>
          <small>
            {assigned.length} {t.assigned}
          </small>
        </div>
        <div className="wire" />
        <div className="node central">
          <Router />
          <strong>MikroTik</strong>
          <small>
            {t.policies} / {data.Policies.length}
          </small>
        </div>
        <div className="fork">
          <span />
          <span />
        </div>
        <div className="exits">
          <div>
            <ShieldCheck />
            {t.viaVpn}
            <small>
              {t.devices} / {routed.length}
            </small>
          </div>
          <div>
            <Globe2 />
            {t.direct}
            <small>
              {t.devices} / {data.Devices.length - routed.length}
            </small>
          </div>
        </div>
      </div>
      <Panel
        title={
          <>
            <Network />
            {t.policies}{" "}
            <small>/{String(data.Policies.length).padStart(2, "0")}</small>
          </>
        }
        action={
          <button
            className="primary"
            onClick={() => navigate("policies", "new")}
          >
            <Plus />
            {t.create}
          </button>
        }
      >
        <div className="matrix head">
          <span>{t.policy}</span>
          <span>{t.mode}</span>
          <span>{t.devices}</span>
          <span>CIDR</span>
          <span>{t.auto}</span>
        </div>
        {data.Policies.map((p) => (
          <button
            className="matrix row"
            key={p.ID}
            onClick={() => navigate("policies", p.ID)}
          >
            <span>
              <strong>{p.Name}</strong>
              <small>{p.Clients}</small>
            </span>
            <Badge p={p} t={t} />
            <span>{members(data, p).length}</span>
            <span>{p.Count}</span>
            <span>
              {p.History[0]?.Hours && p.Mode === "split"
                ? p.History[0].Hours + "h"
                : t.off}
            </span>
            <ArrowUpRight />
          </button>
        ))}
      </Panel>
      {data.Policies.map(
        (p) =>
          (p.Drift || p.Error) && (
            <div className="error" key={p.ID}>
              {p.Name} / {p.Drift ? t.rule_changed : localize(p.Error, t)}
            </div>
          ),
      )}
      <Panel
        title={
          <>
            <MonitorSmartphone />
            {t.devices}
          </>
        }
        action={
          <button onClick={() => navigate("devices")}>
            {t.manage}
            <ArrowUpRight />
          </button>
        }
      >
        {data.Devices.slice(0, 6).map((d) => (
          <div className="line" key={d.IP}>
            <strong>{d.Name || d.IP}</strong>
            <span>{d.IP}</span>
            <span>
              {data.Policies.find((p) => p.ID === d.Policy)?.Name || t.direct}
            </span>
          </div>
        ))}
        {!data.Devices.length && <p>{t.noDevices}</p>}
      </Panel>
      {split > 0 && <p>{t.splitNote}</p>}
    </>
  );
}
