import { useEffect, useState } from "react";
import { request } from "../shared/api";
import type { Inventory, Page } from "../shared/model";
import { initialLanguage, translations } from "../i18n";

export function useManager() {
  const [lang, setLang] = useState(initialLanguage);
  const [data, setData] = useState<Inventory>();
  const [page, setPage] = useState<Page>("overview");
  const [selected, select] = useState("default");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [notice, notify] = useState("");
  const t = translations[lang];

  useEffect(() => {
    document.documentElement.lang = lang;
    localStorage.setItem("vpm.language", lang);
  }, [lang]);

  async function run<T>(job: () => Promise<T>) {
    setBusy(true);
    setError("");
    notify("");

    try {
      return await job();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  async function update(path = "state", body?: object) {
    const result = await run(() => request(path, body));

    if (result) {
      setData(result);

      if (path !== "state") {
        notify(result.Demo ? t.demoSaved : result.RouterUnchanged ? t.unchanged : t.saved);
      }
    }

    return result;
  }

  useEffect(() => {
    void update();
  }, []);

  function navigate(page: Page, id?: string) {
    if (id) select(id);

    setError("");
    notify("");
    setPage(page);
  }

  return {
    lang,
    setLang,
    t,
    page,
    selected,
    navigate,
    update,
    run,
    data,
    busy,
    error,
    notice,
  };
}

export type Manager = ReturnType<typeof useManager> & { data: Inventory };
