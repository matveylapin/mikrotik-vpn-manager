import { useState } from "react";
import {
  Plus,
  Users,
  History,
  Undo2,
  ArrowRight,
  Check,
  Edit3,
} from "lucide-react";
import type { Manager } from "../../app/useManager";
import {
  members,
  scope,
  type Policy,
  type Config,
  type Preview,
} from "../../shared/model";
import { Badge, Panel, Modal } from "../../shared/ui";
import { preview } from "../../shared/api";
import { localize, reason } from "../../i18n";
import { ApplyProgress } from "./ApplyProgress";
import { Routing } from "./Routing";

export function Policies({ m }: { m: Manager }) {
  const { data, t, selected, navigate, busy } = m;
  const p = data.Policies.find((x) => x.ID === selected);
  return (
    <div className="workspace">
      <aside>
        <button
          disabled={busy}
          aria-pressed={!p}
          onClick={() => navigate("policies", "new")}
        >
          <Plus />
          {t.create}
        </button>
        {data.Policies.map((x) => (
          <button
            disabled={busy}
            key={x.ID}
            aria-pressed={x.ID === selected}
            onClick={() => navigate("policies", x.ID)}
          >
            <strong>{x.Name}</strong>
            <small>
              {t[x.Mode]} / {members(data, x).length}
            </small>
          </button>
        ))}
      </aside>
      <div>
        {p ? (
          <Editor key={p.ID + "-" + (p.History[0]?.ID ?? 0)} p={p} m={m} />
        ) : (
          <NameForm m={m} />
        )}
      </div>
    </div>
  );
}

function NameForm({
  m,
  p,
  done,
}: {
  m: Manager;
  p?: Policy;
  done?: () => void;
}) {
  const { data, t, busy, update, navigate } = m;
  const [name, setName] = useState(p?.Name || "");

  return (
    <Panel title={p ? t.rename : t.create}>
      <form
        className="inline"
        onSubmit={async (e) => {
          e.preventDefault();
          const result = await update(p ? "rename" : "create", {
            ...(p ? scope(data, p) : {}),
            Name: name,
          });

          if (result) {
            done?.();

            if (!p) navigate("policies", result.Policies.at(-1)?.ID);
          }
        }}
      >
        <input
          aria-label={t.name}
          required
          maxLength={40}
          placeholder={t.name}
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <button className="primary" disabled={busy || !name.trim()}>
          <Check />
          {p ? t.rename : t.create}
        </button>
      </form>
      {!p && <p>{t.createHint}</p>}
    </Panel>
  );
}

function Editor({ m, p }: { m: Manager; p: Policy }) {
  const { data, t, lang, run, update, busy, error, navigate } = m;
  const [rename, setRename] = useState(false);
  const [review, setReview] = useState<Preview>();
  const last = p.History[0];
  const [config, setConfig] = useState<Config>({
    Mode: last?.Mode ?? "direct",
    Sites: last?.Sites ?? [],
    Hours: last?.Hours ?? 0,
    Extra: last?.Extra ?? "",
    Exclude: last?.Exclude ?? "",
  });
  const clients = members(data, p);
  const names =
    clients.map((d) => (d.Name ? d.Name + " / " : "") + d.IP).join(", ") ||
    t.noMembers;

  async function inspect(id = 0) {
    const r = await run(() =>
      preview({ ...scope(data, p), ...config, ID: id }),
    );

    if (r) setReview(r);
  }

  return (
    <>
      <Panel
        title={
          <>
            {p.Name}
            <Badge p={p} t={t} />
          </>
        }
        action={
          <button
            disabled={busy}
            aria-label={t.rename}
            onClick={() => setRename(!rename)}
          >
            <Edit3 />
          </button>
        }
      >
        {rename && <NameForm p={p} m={m} done={() => setRename(false)} />}
        <div className="clients">
          <Users />
          <span>{names}</span>
          <button disabled={busy} onClick={() => navigate("devices", p.ID)}>
            {t.manage}
            <ArrowRight />
          </button>
        </div>
        <small>
          {p.Clients} / {p.Rule} / {p.Table}
        </small>
        {p.Drift && <p className="error">{t.rule_changed}</p>}
        {p.Error && <p className="error">{localize(p.Error, t)}</p>}
        <fieldset disabled={busy || p.Drift}>
          <Routing value={config} set={setConfig} lang={lang} t={t} />
          <button className="primary" onClick={() => inspect()}>
            {config.Mode === "split" ? t.load : t.review}
            <ArrowRight />
          </button>
        </fieldset>
      </Panel>
      <Panel
        title={
          <>
            <History />
            {t.history}
          </>
        }
      >
        {!last && <p>{t.emptyHistory}</p>}
        {p.History.map((s, i) => (
          <div className="line" key={s.ID}>
            <span>
              {new Date(s.At).toISOString().slice(0, 16).replace("T", " ")} UTC
              <small>{reason(s.Reason, t)}</small>
            </span>
            <span>
              {t[s.Mode]} / {s.NetworkCount ?? 0} CIDR
            </span>
            {i ? (
              <button disabled={busy || p.Drift} onClick={() => inspect(s.ID)}>
                <Undo2 />
                {t.restore}
              </button>
            ) : (
              <span>{t.latest}</span>
            )}
          </div>
        ))}
      </Panel>
      {review && (
        <Modal
          t={t}
          busy={busy}
          title={review.state.ID ? t.rollback : t.review}
          close={() => setReview(undefined)}
        >
          <h3>
            {p.Name} / {t[p.Mode]} -&gt; {t[review.state.Mode]}
          </h3>
          <p>{names}</p>
          <p>
            {p.Rule} / {p.Table}
          </p>
          {busy ? (
            <ApplyProgress policy={p.ID} t={t} />
          ) : review.state.Mode !== "direct" && (
            <>
              <p>
                {review.state.Mode === "split" &&
                  [
                    review.state.Sites?.join(", "),
                    review.state.Hours ? review.state.Hours + "h" : t.off,
                  ]
                    .filter(Boolean)
                    .join(" / ")}
                {review.state.Exclude && (
                  <small>
                    {t.exclude} / {review.state.Exclude}
                  </small>
                )}
              </p>
              {!!review.state.Skipped?.length && (
                <details open>
                  <summary>
                    {t.skippedBroad} ({review.state.Skipped.length})
                  </summary>
                  <pre>
                    {review.state.Skipped.map(
                      ({ Site, CIDR }) => `${Site} / ${CIDR}`,
                    ).join("\n")}
                  </pre>
                </details>
              )}
              <details open>
                <summary>{review.state.Networks?.length ?? 0} CIDR</summary>
                <pre>{review.state.Networks?.join("\n")}</pre>
              </details>
            </>
          )}
          {error && <p className="error">{localize(error, t)}</p>}
          <button
            className="primary"
            disabled={busy}
            onClick={async () => {
              if (
                await update("apply", {
                  ...scope(data, p),
                  Token: review.token,
                })
              )
                setReview(undefined);
            }}
          >
            <Check />
            {busy ? t.applying : data.Demo ? t.demoApply : t.apply}
          </button>
        </Modal>
      )}
    </>
  );
}
