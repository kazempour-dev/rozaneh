/** The parts of the panel that have a picture. */
export type Place = "overview" | "users" | "services" | "tunnels" | "health" | "bot" | "backup" | "settings" | "help" | "more";

const shapes: Record<Place, string> = {
  overview: "M5 21V11a7 7 0 0 1 14 0v10zM12 4v17M5 13h14",
  users: "M9 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7zM2.5 20a6.5 6.5 0 0 1 13 0M16 4.5a3.5 3.5 0 0 1 0 6M18 14.5a6.5 6.5 0 0 1 3.5 5.5",
  services: "M4 5h16v5H4zM4 14h16v5H4zM8 7.5h.01M8 16.5h.01",
  tunnels: "M3 20v-6a9 9 0 0 1 18 0v6M8 20v-5a4 4 0 0 1 8 0v5M3 20h18",
  health: "M3 12h4l3-7 4 14 3-7h4",
  bot: "M21 4 3 11l6 2.5L19 6l-7.5 9 6 4.5zM9 13.5V20l3-3.3",
  backup: "M12 3v11M8 10l4 4 4-4M4 15v5h16v-5",
  settings: "M4 7h9M17 7h3M4 17h3M11 17h9M15 5v4M9 15v4",
  help: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM9.5 9.5a2.5 2.5 0 1 1 3.5 2.3c-.7.3-1 .8-1 1.7M12 16.8h.01",
  more: "M4 6h16M4 12h16M4 18h16",
};

export function Icon({ of }: { of: Place }) {
  return (
    <svg className="icon" viewBox="0 0 24 24" width="24" height="24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d={shapes[of]} />
    </svg>
  );
}
