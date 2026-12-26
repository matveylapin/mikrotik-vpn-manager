export type Mode = "direct" | "split" | "full";
export type Config = {
  Mode: Mode;
  Sites: string[];
  Extra: string;
  Exclude: string;
  Hours: number;
};
export type Revision = Config & {
  NetworkCount?: number;
  Skipped?: { Site: string; CIDR: string }[];
  Networks: string[] | null;
  At: string;
  ID: number;
  Reason: string;
};
export type Device = {
  IP: string;
  MAC: string;
  Name: string;
  Policy: string;
  Bound: boolean;
  Dynamic: boolean;
  Protected: boolean;
};
export type Policy = {
  ID: string;
  Name: string;
  Table: string;
  Clients: string;
  Rule: string;
  Mode: Mode | "unknown";
  History: Revision[];
  Count: number;
  Drift: boolean;
  Error: string;
};
export type Inventory = {
  Demo: boolean;
  RouterUnchanged?: boolean;
  Policies: Policy[];
  Devices: Device[];
  Exclusions: string[];
};
export type Preview = { state: Revision; token: string };
export type Page = "overview" | "policies" | "devices" | "settings";

export function members(data: Inventory, p: Policy) {
  return data.Devices.filter((d) => d.Policy === p.ID);
}

export function scope(data: Inventory, p: Policy) {
  return {
    Policy: p.ID,
    Version: p.History[0]?.ID ?? 0,
    Members: members(data, p).map((x) => x.IP),
  };
}
