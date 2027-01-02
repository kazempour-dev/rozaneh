import type { Key } from "./i18n";
import type { Picture } from "./ui/icons";

export interface Place {
  route: string[];
  name: Key;
  /** Other words that people look for. */
  find: Key;
}

interface Section {
  id: "" | "users" | "services" | "tunnels" | "settings";
  name: Key;
  icon: Picture;
  /** The pages of the section. The first is where the menu leads. */
  tabs: [Place, ...Place[]];
}

/** All of the panel: five sections, each with a few pages. */
export const sections: Section[] = [
  { id: "", name: "menu.overview", icon: "overview", tabs: [{ route: [], name: "menu.overview", find: "find.overview" }] },
  {
    id: "users",
    name: "menu.users",
    icon: "users",
    tabs: [
      { route: ["users"], name: "menu.users", find: "find.users" },
      { route: ["users", "plans"], name: "plans", find: "find.plans" },
      { route: ["users", "bundles"], name: "bundles", find: "find.bundles" },
    ],
  },
  {
    id: "services",
    name: "menu.services",
    icon: "services",
    tabs: [
      { route: ["services"], name: "menu.services", find: "find.services" },
      { route: ["services", "configs"], name: "configs", find: "find.configs" },
      { route: ["services", "traffic"], name: "tab.traffic", find: "find.traffic" },
      { route: ["hide"], name: "tab.hide", find: "find.hide" },
    ],
  },
  {
    id: "tunnels",
    name: "menu.tunnels",
    icon: "tunnels",
    tabs: [
      { route: ["tunnels"], name: "tab.edges", find: "find.tunnels" },
      { route: ["health"], name: "menu.health", find: "find.health" },
    ],
  },
  {
    id: "settings",
    name: "menu.settings",
    icon: "settings",
    tabs: [
      { route: ["settings"], name: "tab.general", find: "find.settings" },
      { route: ["settings", "security"], name: "tab.security", find: "find.security" },
      { route: ["bot"], name: "menu.bot", find: "find.bot" },
      { route: ["backup"], name: "menu.backup", find: "find.backup" },
      { route: ["settings", "advanced"], name: "advanced", find: "find.advanced" },
      { route: ["settings", "log"], name: "audit", find: "find.log" },
    ],
  },
];

/** Steps and pages that no tab leads to. */
const others: Place[] = [
  { route: ["users", "new"], name: "user.add", find: "find.new" },
  { route: ["join"], name: "join", find: "find.join" },
  { route: ["help"], name: "menu.help", find: "find.help" },
];

export const places = [...sections.flatMap((s) => s.tabs), ...others];

const same = (a: string[], b: string[]) => a.length === b.length && a.every((part, i) => part === b[i]);

/** The section of an address, and its tab unless the address is that of one thing, such as a user. */
export function placeOf(address: string[]): { section?: Section; tab?: Place } {
  // "users/filter/soon" is the list of users, already filtered.
  const route = address[1] === "filter" ? address.slice(0, 1) : address;
  for (const section of sections) {
    const tab = section.tabs.find((p) => same(p.route, route));
    if (tab) return { section, tab };
  }
  // "hide/x" is the domain of a server in Iran.
  const first = route[0] === "join" || route[0] === "hide" ? "tunnels" : route[0];
  return { section: sections.find((s) => s.id === first) };
}
