import { list, type Online, type User } from "../api/client";
import { type Key, useSpeech } from "../i18n";
import { Icon } from "./icons";
import { serviceName } from "./service";

/** How many devices are connected, or else when the last one was. */
export function Devices({ user }: { user: User }) {
  const { t } = useSpeech();
  return (
    <>
      {t("devices.now", { n: user.connected, all: user.devices })}
      {user.relayed > 0 && <span className="soft small"> ({t("devices.relayed", { n: user.relayed })})</span>}
      <LastOnline user={user} />
    </>
  );
}

function LastOnline({ user }: { user: User }) {
  const { t, ago, date } = useSpeech();
  if (user.connected > 0) return <span className="seen good">{t("seen.now")}</span>;
  if (user.seenAt) {
    return (
      <span className="seen soft" title={date(user.seenAt, true)}>
        {t("seen", { ago: ago(user.seenAt) })}
      </span>
    );
  }
  return <span className="seen soft">{t(user.total > 0 ? "seen.unknown" : "seen.never")}</span>;
}

/** The devices that are connected now, with what is known about each. */
export function DeviceList({ user }: { user: User }) {
  const devices = list(user.online);
  if (devices.length === 0) return null;
  return (
    <ul className="lines gadgets">
      {devices.map((d, i) => (
        <li key={`${d.since}${i}`}>
          <span className="badge">
            <Icon of="devices" />
          </span>
          <Gadget device={d} />
        </li>
      ))}
    </ul>
  );
}

const protocols: Record<string, string> = { amneziawg: "AmneziaWG", openconnect: "OpenConnect", openvpn: "OpenVPN" };

function Gadget({ device }: { device: Online }) {
  const { t, ago } = useSpeech();
  const names = list(device.kinds).map((k) => {
    const system = k.system && t(`system.${k.system}`);
    return k.app && system ? t("device.app", { app: k.app, system }) : k.app || system;
  });
  const ways = list(device.ways).map((w) => (w === "links" ? t("way.links") : serviceName(t, { id: w, name: protocols[w] ?? w })));
  const route: Key = device.relayed ? "device.relayed" : "device.direct";
  return (
    <div className="grow">
      <strong>{names.length > 0 ? names.join(t("and")) : t("device.unknown")}</strong>
      <p className="soft small">{[ways.join(t("and")), t(route), t("device.since", { ago: ago(device.since) })].join(t("comma"))}</p>
    </div>
  );
}
