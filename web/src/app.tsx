import { useCallback, useEffect, useState } from "react";

import { api, ask, onSignedOut, type Session } from "./api/client";
import { useQuery } from "./api/query";
import { type Key, useSpeech } from "./i18n";
import { BackupPage } from "./pages/backup";
import { BotPage } from "./pages/bot";
import { BundlesPage } from "./pages/bundles";
import { ConfigsPage } from "./pages/configs";
import { HealthPage } from "./pages/health";
import { HelpPage } from "./pages/help";
import { HidePage } from "./pages/hide";
import { JoinPage } from "./pages/join";
import { MorePage } from "./pages/more";
import { OverviewPage } from "./pages/overview";
import { PlansPage } from "./pages/plans";
import { ServicePage } from "./pages/service";
import { ServicesPage } from "./pages/services";
import { SettingsPage } from "./pages/settings";
import { SetupPage } from "./pages/setup";
import { SignInPage } from "./pages/sign-in";
import { TrafficPage } from "./pages/traffic";
import { TunnelsPage } from "./pages/tunnels";
import { NewUserPage, UserPage } from "./pages/user";
import { UsersPage } from "./pages/users";
import { to, useRoute } from "./route";
import { SessionContext } from "./session";
import { Icon } from "./ui/icons";
import { Mark, Waiting } from "./ui/parts";

export const menu = ["", "users", "services", "tunnels", "health", "bot", "backup", "settings", "help"] as const;

const nameOf = (item: (typeof menu)[number]): Key => (item === "" ? "menu.overview" : `menu.${item}`);

export function App() {
  const [session, setSession] = useState<Session>();
  const question = useCallback(() => ask(api.GET("/session")), []);
  const { data, error, reload } = useQuery(question);
  useEffect(() => onSignedOut(() => setSession({ signedIn: false, needsCode: false, ready: false, passkeys: false })), []);

  const known = session ?? data;
  if (!known) {
    return (
      <main className="flow">
        <Waiting error={error} retry={reload} />
      </main>
    );
  }
  return (
    <SessionContext value={setSession}>
      <Screen session={{ ...known, passkeys: known.passkeys || (data?.passkeys ?? false) }} />
    </SessionContext>
  );
}

function Screen({ session }: { session: Session }) {
  const { t } = useSpeech();
  const route = useRoute();
  const [first = "", second, third] = route;
  const address = route.join("/");
  useEffect(() => {
    scrollTo(0, 0);
  }, [address]);

  if (!session.signedIn) return <SignInPage session={session} />;
  if (!session.ready) return <SetupPage />;
  if (first === "join") return <JoinPage />;
  if (first === "hide") return <HidePage key={second} edge={second} />;
  if (first === "users" && second === "new") return <NewUserPage />;

  const current = (menu as readonly string[]).includes(first) ? first : first === "more" ? "more" : "";
  return (
    <div className="frame">
      <a
        className="skip"
        href={to(...route)}
        onClick={(e) => {
          e.preventDefault();
          document.getElementById("content")?.focus();
        }}
      >
        {t("skip")}
      </a>
      <nav className="menu" aria-label={t("menu")}>
        <a className="brand" href={to()}>
          <Mark dark />
          {t("name")}
        </a>
        {menu.map((item) => (
          <a key={item} href={item ? to(item) : to()} aria-current={current === item ? "page" : undefined}>
            <Icon of={item || "overview"} />
            {t(nameOf(item))}
          </a>
        ))}
      </nav>
      <Content first={first} second={second} third={third} />
      <nav className="bar" aria-label={t("menu")}>
        {(["", "users", "tunnels"] as const).map((item) => (
          <a key={item} href={item ? to(item) : to()} aria-current={current === item ? "page" : undefined}>
            <Icon of={item || "overview"} />
            {t(nameOf(item))}
          </a>
        ))}
        <a href={to("more")} aria-current={["", "users", "tunnels"].includes(current) ? undefined : "page"}>
          <Icon of="more" />
          {t("menu.more")}
        </a>
      </nav>
    </div>
  );
}

function Content({ first, second, third }: { first: string; second?: string; third?: string }) {
  switch (first) {
    case "users":
      if (second === "bundles") return <BundlesPage />;
      if (second === "plans") return <PlansPage />;
      return second ? <UserPage key={second} id={second} fresh={third === "ready"} edit={third === "edit"} /> : <UsersPage />;
    case "services":
      if (second === "configs") return <ConfigsPage />;
      if (second === "traffic") return <TrafficPage />;
      return second ? <ServicePage key={second} id={second} /> : <ServicesPage />;
    case "tunnels":
      return <TunnelsPage />;
    case "health":
      return <HealthPage />;
    case "bot":
      return <BotPage />;
    case "backup":
      return <BackupPage />;
    case "settings":
      return <SettingsPage />;
    case "help":
      return <HelpPage key={second} guide={second} />;
    case "more":
      return <MorePage />;
    default:
      return <OverviewPage />;
  }
}
