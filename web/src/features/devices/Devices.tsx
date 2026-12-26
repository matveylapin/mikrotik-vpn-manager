import { useState } from "react";
import { Lock, Search, Pin, Plus, Network } from "lucide-react";
import type { Manager } from "../../app/useManager";
import type { Device } from "../../shared/model";
import { Panel, Modal } from "../../shared/ui";
import { localize } from "../../i18n";

type Change = {
  IP: string;
  From: string;
  Policy: string;
  MAC: string;
  reserve: boolean;
};

export function Devices({ m }: { m: Manager }) {
  const { t, data, busy, update, error } = m;
  const [query, search] = useState("");
  const [ip, setIP] = useState("");
  const [target, setTarget] = useState(
    data.Policies.find((p) => p.ID === m.selected)?.ID || "default",
  );
  const [pending, setPending] = useState<Change>();
  const options = data.Policies.map((p) => (
    <option value={p.ID} key={p.ID} disabled={p.Drift}>
      {p.Name} / {t[p.Mode]}
    </option>
  ));
  const label = (id: string) =>
    data.Policies.find((p) => p.ID === id)?.Name || t.unassigned;
  const filtered = data.Devices.filter((d) =>
    [d.IP, d.MAC, d.Name, label(d.Policy)]
      .join(" ")
      .toLowerCase()
      .includes(query.trim().toLowerCase()),
  );

  function change(d: Device, to: string, reserve = false) {
    setPending({ IP: d.IP, From: d.Policy, Policy: to, MAC: d.MAC, reserve });
  }

  async function submit() {
    if (!pending) return;

    if (await update(pending.reserve ? "reserve" : "assign", pending)) {
      setIP("");
      setPending(undefined);
    }
  }

  return (
    <>
      <Panel
        title={
          <>
            <Network />
            {t.devices} / {filtered.length}
          </>
        }
        action={
          <label className="search">
            <Search />
            <input
              aria-label={t.search}
              placeholder={t.search}
              value={query}
              onChange={(e) => search(e.target.value)}
            />
          </label>
        }
      >
        {filtered.map((d) => (
          <div key={d.IP} className="device">
            <span>
              <strong>{d.Name || t.unknown}</strong>
              <small>{d.MAC || t.manual}</small>
            </span>
            <span>
              {d.IP}
              <small>
                {d.Bound ? t.bound : d.MAC ? t.inactive : t.unknown}
              </small>
            </span>
            {d.Protected && !d.Policy ? (
              <span>
                <Lock />
                {t.protected}
              </span>
            ) : (
              <select
                aria-label={d.IP}
                disabled={busy}
                value={d.Policy}
                onChange={(e) => change(d, e.target.value)}
              >
                <option value="">{t.unassigned}</option>
                {options}
              </select>
            )}
            {d.Dynamic && d.Bound && !d.Protected && (
              <button disabled={busy} onClick={() => change(d, d.Policy, true)}>
                <Pin />
                {t.reserve}
              </button>
            )}
          </div>
        ))}
        {!filtered.length && <p>{t.noDevices}</p>}
      </Panel>
      <Panel title={t.manualClient}>
        <form
          className="inline"
          onSubmit={(e) => {
            e.preventDefault();
            setPending({
              IP: ip.trim(),
              From: "",
              Policy: target,
              MAC: "",
              reserve: false,
            });
          }}
        >
          <input
            aria-label="IPv4"
            placeholder="192.168.1.10"
            required
            value={ip}
            onChange={(e) => setIP(e.target.value)}
          />
          <select
            aria-label={t.policy}
            value={target}
            onChange={(e) => setTarget(e.target.value)}
          >
            {options}
          </select>
          <button disabled={busy} className="primary">
            <Plus />
            {t.add}
          </button>
        </form>
        <p>{t.ipNote}</p>
      </Panel>
      {pending && (
        <Modal
          title={pending.reserve ? t.reserve : t.review}
          busy={busy}
          close={() => setPending(undefined)}
          t={t}
        >
          <p>
            {pending.IP} / {pending.MAC || t.manual}
          </p>
          <p>
            {pending.reserve
              ? t.reserveNote
              : label(pending.From) + " -> " + label(pending.Policy)}
          </p>
          {!pending.reserve && <p>{t.ipNote}</p>}
          {error && <p className="error">{localize(error, t)}</p>}
          <button className="primary" disabled={busy} onClick={submit}>
            {data.Demo ? t.demoApply : t.apply}
          </button>
        </Modal>
      )}
    </>
  );
}
