import type { Inventory, Preview } from "./model";

export async function request<T = Inventory>(
  path: string,
  body?: object,
): Promise<T> {
  const response = await fetch(
    "/api/" + path,
    body
      ? {
          method: "POST",
          headers: { "Content-Type": "application/json", "X-VPM": "1" },
          body: JSON.stringify(body),
        }
      : { cache: "no-store" },
  );

  if (!response.ok) throw new Error((await response.text()).trim());

  return response.json();
}

export const preview = (body: object) => request<Preview>("preview", body);
