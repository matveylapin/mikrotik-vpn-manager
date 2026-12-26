import { useState } from "react";
import { Plus, Check, Clock3 } from "lucide-react";
import { modes } from "../../shared/ui";
import type { Config } from "../../shared/model";
import { interval, type Language, type Messages } from "../../i18n";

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

export function Routing({
  value,
  set,
  t,
  lang,
}: {
  value: Config;
  set: (c: Config) => void;
  t: Messages;
  lang: Language;
}) {
  const [domain, edit] = useState("");

  function toggle(site: string) {
    const Sites = value.Sites.includes(site)
      ? value.Sites.filter((x) => x !== site)
      : [...value.Sites, site];
    set({ ...value, Sites });
  }

  return (
    <>
      <div className="modes">
        {(["direct", "split", "full"] as const).map((mode) => {
          const Icon = modes[mode];
          return (
            <button
              key={mode}
              aria-pressed={value.Mode === mode}
              onClick={() => set({ ...value, Mode: mode })}
            >
              <Icon />
              {t[mode]}
            </button>
          );
        })}
      </div>
      <p>
        {
          t[
            (
              {
                direct: "directNote",
                full: "fullNote",
                split: "splitNote",
              } as const
            )[value.Mode]
          ]
        }
      </p>
      {value.Mode === "split" && (
        <>
          <h3>
            {t.services} / {value.Sites.length}
          </h3>
          <div className="tags">
            {[...new Set([...Object.keys(catalog), ...value.Sites])].map(
              (site) => {
                const selected = value.Sites.includes(site);
                return (
                  <button
                    key={site}
                    aria-pressed={selected}
                    onClick={() => toggle(site)}
                  >
                    {selected ? <Check /> : <Plus />}
                    {catalog[site] || site}
                  </button>
                );
              },
            )}
          </div>
          <form
            className="inline"
            onSubmit={(e) => {
              e.preventDefault();
              const site = domain.trim().toLowerCase();

              if (site && !value.Sites.includes(site)) toggle(site);

              edit("");
            }}
          >
            <input
              aria-label={t.domain}
              placeholder={t.domain}
              maxLength={100}
              required
              value={domain}
              onChange={(e) => edit(e.target.value)}
            />
            <button>
              <Plus />
              {t.add}
            </button>
          </form>
          <label>
            {t.custom}
            <textarea
              rows={3}
              placeholder={t.perLine}
              value={value.Extra}
              onChange={(e) => set({ ...value, Extra: e.target.value })}
            />
          </label>
          <label className="inline">
            <Clock3 />
            {t.auto}
            <select
              value={value.Hours}
              onChange={(e) => set({ ...value, Hours: Number(e.target.value) })}
            >
              {[0, 6, 12, 24].map((h) => (
                <option value={h} key={h}>
                  {h ? interval(h, lang) : t.off}
                </option>
              ))}
            </select>
          </label>
        </>
      )}
      {value.Mode !== "direct" && (
        <label>
          {t.exclude}
          <textarea
            rows={2}
            placeholder={t.perLine}
            value={value.Exclude}
            onChange={(e) => set({ ...value, Exclude: e.target.value })}
          />
        </label>
      )}
    </>
  );
}
