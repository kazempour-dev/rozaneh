import type { ServiceStatus } from "../api/client";
import type { Key, useSpeech } from "../i18n";

type Speak = ReturnType<typeof useSpeech>["t"];

/** Most services have a name of their own. The others get one in the language of the panel. */
export function serviceName(t: Speak, service: { id: string; name: string }): string {
  if (service.id === "dns") return t("service.dns");
  if (service.id === "telegram") return t("service.telegram");
  return service.name;
}

export function serviceState(s: ServiceStatus): { key: Key; good: boolean } {
  if (!s.on) return { key: "off", good: false };
  if (s.closed) return { key: "service.closed", good: false };
  if (s.running) return { key: "on", good: true };
  return { key: s.needsDomain ? "service.needsDomain" : "service.broken", good: false };
}
