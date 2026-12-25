import React, { useState, useEffect } from "react";
import { createRoot } from "react-dom/client";
import {
  Route,
  ArrowRight,
  Network,
  Globe2,
  History,
  Waypoints,
  Clock3,
  Plus,
  Check,
  RefreshCw,
  X,
  Undo2,
  Shield,
} from "lucide-react";
import "./style.css";
import {
  initialLanguage,
  translations,
  localize,
  subnetCount,
  interval,
  reason,
} from "./i18n";

const catalog: Record<string, string> = {
  "youtube.com": "YouTube",
  "telegram.org": "Telegram",
  "discord.com": "Discord",
  "instagram.com": "Instagram",
  "chatgpt.com": "ChatGPT",
  "github.com": "GitHub",
  "netflix.com": "Netflix",
  "x.com": "X",
};

function modeOptions(t: typeof translations.en) {
  return [
    ["direct", t.direct, t.noVpn, ArrowRight],
    ["split", t.split, t.byIP, Waypoints],
    ["full", t.full, t.through, Globe2],
  ] as const;
}

type Config = { Mode: string; Sites: string[]; Extra: string; Hours: number };

type State = Config & {
  Networks: string[];
  At: string;
  ID: number;
  Reason: string;
};

type Info = { history: State[]; status: string; mode: string; error: string };

const init: Config = {
  Mode: "split",
  Sites: ["telegram.org"],
  Extra: "",
  Hours: 0,
};

async function api(path: string, body?: object) {
  const r = await fetch(
    "/api/" + path,
    body
      ? {
          method: "POST",
          headers: { "Content-Type": "application/json", "X-VPM": "1" },
          body: JSON.stringify(body),
        }
      : {},
  );

  if (!r.ok) throw new Error(await r.text());

  return r.json();
}

function App() {
  const [lang, setLang] = useState(initialLanguage);
  const t = translations[lang];
  const modes = modeOptions(t);

  useEffect(() => {
    document.documentElement.lang = lang;
    localStorage.setItem("vpm.language", lang);
  }, [lang]);

  const date = (s: string) =>
    new Date(s).toLocaleString(lang, {
      day: "numeric",
      month: "short",
      hour: "2-digit",
      minute: "2-digit",
    });

  const label = (m: string) => modes.find((x) => x[0] === m)?.[1] || t.unknown;

  const [info, set] = useState<Info>(),
    [cfg, edit] = useState<Config>(init),
    [busy, wait] = useState(false),
    [err, error] = useState(""),
    [addSite, add] = useState(""),
    [hist, toggle] = useState(false),
    [preview, show] = useState<{ state: State; token?: string }>(),
    [msg, say] = useState("");

  const cur = info?.history[0],
    demo = info?.status === "demo",
    split = cfg.Mode === "split";

  const update = (patch: Partial<Config>) => {
    edit({ ...cfg, ...patch });
    say("");
    error("");
  };

  async function act(path: string, body?: object) {
    wait(true);
    error("");
    say("");

    try {
      const res = await api(
        path,
        body ? { ...body, Version: cur?.ID || 0 } : undefined,
      );

      if (path === "preview") {
        show(res);
        return;
      }

      set(res);
      const s = res.history[0];

      if (s) {
        edit({
          Mode: s.Mode,
          Sites: s.Sites || [],
          Extra: s.Extra,
          Hours: s.Hours,
        });
      }

      show(undefined);

      if (path !== "state") {
        toggle(false);
        say(res.status === "demo" ? "demoSaved" : "saved");
      }
    } catch (e) {
      error((e as Error).message);
    } finally {
      wait(false);
    }
  }

  useEffect(() => {
    void act("state");
  }, []);

  const select = (x: string) =>
    update({
      Sites: cfg.Sites.includes(x)
        ? cfg.Sites.filter((y) => x !== y)
        : [...cfg.Sites, x],
    });

  const mode = info?.mode || (demo ? cur?.Mode : "");

  return (
    <>
      <header>
        <div className="wrap bar">
          <b className="brand">
            <span className="logo">
              <Route />
            </span>
            VPN Manager
          </b>
          <select
            className="language"
            aria-label={t.language}
            value={lang}
            onChange={(e) => setLang(e.target.value === "ru" ? "ru" : "en")}
          >
            <option value="ru">RU</option>
            <option value="en">EN</option>
          </select>
          <span className="tag">
            {demo
              ? t.demoLabel
              : info?.mode
                ? t.connected
                : info
                  ? t.offline
                  : t.connecting}
          </span>
        </div>
      </header>
      <main className="wrap">
        <div className="bar title">
          <h1>{hist ? t.history : t.routing}</h1>
          <button className="ghost" onClick={() => toggle(!hist)}>
            {hist ? <Route /> : <History />}
            {hist ? t.manage : t.history}
          </button>
        </div>
        {info && !demo && !mode && (
          <p role="alert">{localize(info.status, t)}</p>
        )}
        {info?.error && <p role="alert">{localize(info.error, t)}</p>}
        {msg && (
          <p role="status">{msg === "demoSaved" ? t.demoSaved : t.saved}</p>
        )}
        {hist ? (
          <section>
            {!info?.history.length && <p>{t.emptyHistory}</p>}
            {info?.history.map((s, i) => (
              <div className="bar event" key={s.ID}>
                <div>
                  <b>
                    {label(s.Mode)} · {subnetCount(s.Networks.length, lang)}
                  </b>
                  <small>
                    {date(s.At)} · {reason(s.Reason, t)}
                  </small>
                </div>
                {i === 0 ? (
                  t.latest
                ) : (
                  <button className="ghost" onClick={() => show({ state: s })}>
                    <Undo2 />
                    {t.restore}
                  </button>
                )}
              </div>
            ))}
          </section>
        ) : (
          <div className="layout">
            <div>
              <section>
                <h2>{t.mode}</h2>
                <div className="modes">
                  {modes.map(([key, title, sub, Icon]) => (
                    <button
                      key={key}
                      aria-pressed={cfg.Mode === key}
                      onClick={() => update({ Mode: key })}
                    >
                      <Icon />
                      <b>{title}</b>
                      <small>{sub}</small>
                    </button>
                  ))}
                </div>
              </section>
              {split && (
                <section>
                  <div className="bar">
                    <h2>{t.services}</h2>
                    <span className="count">
                      {t.selected} {cfg.Sites.length}
                    </span>
                  </div>
                  <div className="sites">
                    {Array.from(
                      new Set([...Object.keys(catalog), ...cfg.Sites]),
                    ).map((x) => (
                      <button
                        key={x}
                        aria-pressed={cfg.Sites.includes(x)}
                        onClick={() => select(x)}
                      >
                        <span>{catalog[x] || x}</span>
                        <i>{cfg.Sites.includes(x) && <Check />}</i>
                      </button>
                    ))}
                  </div>
                  <form
                    onSubmit={(e) => {
                      e.preventDefault();
                      const x = addSite.trim().toLowerCase();

                      if (x && !cfg.Sites.includes(x)) select(x);
                      add("");
                    }}
                  >
                    <input
                      type="text"
                      aria-label={t.domain}
                      placeholder={t.hint}
                      value={addSite}
                      onChange={(e) => add(e.target.value)}
                    />
                    <button className="ghost">
                      <Plus />
                      {t.add}
                    </button>
                  </form>
                  <label>
                    {t.custom}
                    <textarea
                      placeholder={t.perLine}
                      value={cfg.Extra}
                      onChange={(e) => update({ Extra: e.target.value })}
                    />
                  </label>
                </section>
              )}
            </div>
            <aside>
              <section className="summary">
                <Network />
                <small>{demo ? t.demoConfig : t.rule}</small>
                <strong>{label(mode || "")}</strong>
                <div className="bar">
                  <span>{t.networks}</span>
                  <b>{cur?.Networks.length ?? "—"}</b>
                </div>
                <div className="bar">
                  <span>{t.applied}</span>
                  <b>{cur ? date(cur.At) : "—"}</b>
                </div>
              </section>
              <section>
                {split && (
                  <label>
                    <Clock3 /> {t.auto}
                    <select
                      value={cfg.Hours}
                      onChange={(e) => update({ Hours: +e.target.value })}
                    >
                      {[0, 6, 12, 24].map((x) => (
                        <option key={x} value={x}>
                          {x ? interval(x, lang) : t.off}
                        </option>
                      ))}
                    </select>
                  </label>
                )}
                <p>
                  {split
                    ? t.splitNote
                    : cfg.Mode === "full"
                      ? t.fullNote
                      : t.directNote}
                </p>
                <button
                  className="primary"
                  disabled={busy || !info || (!demo && !mode)}
                  onClick={() => act("preview", cfg)}
                >
                  {busy ? <RefreshCw /> : <Shield />}
                  {busy ? t.loading : split ? t.load : t.review}
                </button>
                {err && !preview && <p role="alert">{localize(err, t)}</p>}
              </section>
            </aside>
          </div>
        )}
        {preview && (
          <dialog
            ref={(el) => {
              if (el && !el.open) el.showModal();
            }}
            onCancel={(e) => {
              e.preventDefault();

              if (!busy) show(undefined);
            }}
          >
            <div className="bar">
              <h2>
                {preview.token ? t.preview : t.rollback} ·{" "}
                {label(preview.state.Mode)}
              </h2>
              <button
                aria-label={t.close}
                disabled={busy}
                onClick={() => show(undefined)}
              >
                <X />
              </button>
            </div>
            <p>{demo ? t.demoNote : t.liveNote}</p>
            {preview.state.Mode === "split" && (
              <>
                <p>
                  {subnetCount(preview.state.Networks.length, lang)} ·{" "}
                  {preview.state.Sites.join(", ")}
                </p>
                <pre>{preview.state.Networks.join("\n")}</pre>
              </>
            )}
            {err && <p role="alert">{localize(err, t)}</p>}
            <button
              className="primary"
              disabled={busy}
              onClick={() =>
                preview.token
                  ? act("apply", { Token: preview.token })
                  : act("rollback", { ID: preview.state.ID })
              }
            >
              {busy ? t.applying : demo ? t.demoApply : t.apply}
            </button>
          </dialog>
        )}
      </main>
    </>
  );
}

createRoot(document.getElementById("root")!).render(<App />);
