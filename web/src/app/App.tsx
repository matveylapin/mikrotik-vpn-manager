import {
  Terminal,
  PanelsTopLeft,
  Network,
  SlidersHorizontal,
  Settings,
  RefreshCw,
  Languages,
  Router,
  Check,
  TriangleAlert,
} from "lucide-react";
import { useManager } from "./useManager";
import { localize } from "../i18n";
import { Overview } from "../features/overview/Overview";
import { Policies } from "../features/policies/Policies";
import { Devices } from "../features/devices/Devices";
import { SettingsPage } from "../features/settings/SettingsPage";

const pages = {
  overview: [PanelsTopLeft, Overview],
  policies: [SlidersHorizontal, Policies],
  devices: [Network, Devices],
  settings: [Settings, SettingsPage],
} as const;

export function App() {
  const m = useManager();
  const {
    page,
    navigate,
    t,
    lang,
    setLang,
    data,
    busy,
    error,
    notice,
    update,
  } = m;
  const Screen = pages[page][1];

  return (
    <>
      <header className="bar">
        <div className="frame top">
          <div className="brand">
            <Terminal />
            vpm<span>/</span>
            <small>MikroTik</small>
          </div>
          <nav>
            {(Object.keys(pages) as (keyof typeof pages)[]).map((key) => {
              const Icon = pages[key][0];
              return (
                <button
                  key={key}
                  disabled={busy}
                  aria-current={key === page ? "page" : undefined}
                  onClick={() => navigate(key)}
                >
                  <Icon />
                  {t[key]}
                </button>
              );
            })}
          </nav>
          <div className="tools">
            <button
              title={t.language}
              onClick={() => setLang(lang === "en" ? "ru" : "en")}
            >
              <Languages />
              {lang.toUpperCase()}
            </button>
            <button
              title={t.refresh}
              aria-label={t.refresh}
              disabled={busy}
              onClick={() => update()}
            >
              <RefreshCw className={busy ? "spin" : ""} />
            </button>
          </div>
        </div>
      </header>
      <main className="frame">
        <div className="heading">
          <h1>
            <span>&gt; </span>
            {t[page]}
            <i />
          </h1>
          <div className={"connection " + (data?.Demo ? "demo" : "")}>
            <Router />
            {!data ? t.unknown : data.Demo ? t.demoLabel : "RouterOS / REST"}
          </div>
        </div>
        {busy && (
          <div role="status" className="loading">
            {t.loading}
          </div>
        )}
        {error && (
          <div role="alert" className="error">
            <TriangleAlert />
            {localize(error, t)}
          </div>
        )}
        {notice && (
          <div className="success" role="status">
            <Check />
            {notice}
          </div>
        )}
        {data && <Screen m={{ ...m, data }} />}
        <footer>
          vpm / IPv4<span>{data?.Demo ? t.demoNote : t.defaultDirect}</span>
        </footer>
      </main>
    </>
  );
}
