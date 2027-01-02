import { type ComponentType, lazy, type ReactNode, Suspense, useCallback, useEffect, useState } from "react";

import { api, ask, onSignedOut, type Session } from "./api/client";
import { forgetAnswers, useQuery } from "./api/query";
import { useSpeech } from "./i18n";
import { type Place, placeOf, sections } from "./places";
import { to, useRoute } from "./route";
import { SessionContext } from "./session";
import { Finder } from "./ui/finder";
import { Icon } from "./ui/icons";
import { LanguageButton, Mark, Waiting } from "./ui/parts";

const loaders: (() => Promise<unknown>)[] = [];

/** A page whose code arrives when it is opened, or in a quiet moment before. */
function page<P>(loader: () => Promise<ComponentType<P>>) {
  loaders.push(loader);
  return lazy(async () => ({ default: await loader() }));
}

const OverviewPage = page(() => import("./pages/overview").then((m) => m.OverviewPage));
const UsersPage = page(() => import("./pages/users").then((m) => m.UsersPage));
const UserPage = page(() => import("./pages/user").then((m) => m.UserPage));
const NewUserPage = page(() => import("./pages/user").then((m) => m.NewUserPage));
const PlansPage = page(() => import("./pages/plans").then((m) => m.PlansPage));
const BundlesPage = page(() => import("./pages/bundles").then((m) => m.BundlesPage));
const ServicesPage = page(() => import("./pages/services").then((m) => m.ServicesPage));
const ServicePage = page(() => import("./pages/service").then((m) => m.ServicePage));
const ConfigsPage = page(() => import("./pages/configs").then((m) => m.ConfigsPage));
const TrafficPage = page(() => import("./pages/traffic").then((m) => m.TrafficPage));
const HidePage = page(() => import("./pages/hide").then((m) => m.HidePage));
const TunnelsPage = page(() => import("./pages/tunnels").then((m) => m.TunnelsPage));
const JoinPage = page(() => import("./pages/join").then((m) => m.JoinPage));
const HealthPage = page(() => import("./pages/health").then((m) => m.HealthPage));
const SettingsPage = page(() => import("./pages/settings").then((m) => m.SettingsPage));
const SecurityPage = page(() => import("./pages/settings-security").then((m) => m.SecurityPage));
const AdvancedPage = page(() => import("./pages/settings-advanced").then((m) => m.AdvancedPage));
const LogPage = page(() => import("./pages/settings-log").then((m) => m.LogPage));
const BotPage = page(() => import("./pages/bot").then((m) => m.BotPage));
const BackupPage = page(() => import("./pages/backup").then((m) => m.BackupPage));
// The guides are long, and not everybody reads them.
const HelpPage = lazy(async () => ({ default: (await import("./pages/help")).HelpPage }));
const SetupPage = lazy(async () => ({ default: (await import("./pages/setup")).SetupPage }));
const SignInPage = lazy(async () => ({ default: (await import("./pages/sign-in")).SignInPage }));

/** Fetches the other pages when the first one stands, so that the menu answers at once. */
function useAllPages() {
  useEffect(() => {
    const timer = setTimeout(() => {
      // A page that fails to load now is fetched again when it is opened.
      for (const loader of loaders) loader().catch(() => {});
    }, 1500);
    return () => clearTimeout(timer);
  }, []);
}

export function App() {
  const [session, setSession] = useState<Session>();
  const question = useCallback(() => ask(api.GET("/session")), []);
  const { data, error, reload } = useQuery(question);
  const change = useCallback((next: Session) => {
    forgetAnswers();
    setSession(next);
  }, []);
  useEffect(() => onSignedOut(() => change({ signedIn: false, needsCode: false, ready: false, passkeys: false })), [change]);

  const known = session ?? data;
  if (!known) {
    return (
      <main className="flow">
        <Waiting error={error} retry={reload} />
      </main>
    );
  }
  return (
    <SessionContext value={change}>
      <Suspense fallback={<main className="flow"><Waiting /></main>}>
        <Screen session={{ ...known, passkeys: known.passkeys || (data?.passkeys ?? false) }} />
      </Suspense>
    </SessionContext>
  );
}

function Screen({ session }: { session: Session }) {
  const route = useRoute();
  const address = route.join("/");
  useEffect(() => {
    scrollTo(0, 0);
  }, [address]);

  if (!session.signedIn) return <SignInPage session={session} />;
  if (!session.ready) return <SetupPage />;
  return (
    <Frame route={route}>
      <Suspense fallback={<main className="page"><Waiting /></main>}>
        <Content route={route} />
      </Suspense>
    </Frame>
  );
}

function Frame({ route, children }: { route: string[]; children: ReactNode }) {
  const { t } = useSpeech();
  const { section, tab } = placeOf(route);
  useAllPages();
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
        {sections.map((s) => (
          <a key={s.id} href={to(...s.tabs[0].route)} aria-current={section === s ? "page" : undefined}>
            <Icon of={s.icon} />
            {t(s.name)}
          </a>
        ))}
      </nav>
      <div className="body">
        <header className="top">
          <a className="brand" href={to()}>
            <Mark />
            {t("name")}
          </a>
          <Finder />
          <a className="tool" href={to("help")} aria-current={route[0] === "help" ? "page" : undefined}>
            <Icon of="help" />
            <span>{t("menu.help")}</span>
          </a>
          <LanguageButton />
        </header>
        {section && tab && section.tabs.length > 1 && <Tabs name={t(section.name)} tabs={section.tabs} current={tab} />}
        {children}
      </div>
    </div>
  );
}

function Tabs({ name, tabs, current }: { name: string; tabs: Place[]; current: Place }) {
  const { t } = useSpeech();
  return (
    <nav className="tabs" aria-label={t("tabs", { name })}>
      {tabs.map((p) => (
        <a
          key={p.name}
          ref={(link) => {
            // On a phone the row can be longer than the screen.
            if (p === current) link?.scrollIntoView({ block: "nearest", inline: "nearest" });
          }}
          href={to(...p.route)}
          aria-current={p === current ? "page" : undefined}
        >
          {t(p.name)}
        </a>
      ))}
    </nav>
  );
}

function Content({ route: [first, second, third] }: { route: string[] }) {
  switch (first) {
    case "users":
      if (second === "new") return <NewUserPage />;
      if (second === "bundles") return <BundlesPage />;
      if (second === "plans") return <PlansPage />;
      if (second === "filter") return <UsersPage key={third} show={third} />;
      return second ? <UserPage key={second} id={second} fresh={third === "ready"} edit={third === "edit"} /> : <UsersPage />;
    case "services":
      if (second === "configs") return <ConfigsPage />;
      if (second === "traffic") return <TrafficPage />;
      return second ? <ServicePage key={second} id={second} /> : <ServicesPage />;
    case "hide":
      return <HidePage key={second} edge={second} />;
    case "tunnels":
      return <TunnelsPage />;
    case "join":
      return <JoinPage />;
    case "health":
      return <HealthPage />;
    case "settings":
      if (second === "security") return <SecurityPage />;
      if (second === "advanced") return <AdvancedPage />;
      if (second === "log") return <LogPage />;
      return <SettingsPage />;
    case "bot":
      return <BotPage />;
    case "backup":
      return <BackupPage />;
    case "help":
      return <HelpPage key={second} guide={second} />;
    default:
      return <OverviewPage />;
  }
}
