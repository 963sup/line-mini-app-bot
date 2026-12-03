import React, { createContext, useContext, useEffect, useMemo, useState } from "react";
import type { components } from "@repo/api-client";
import { useSession } from "./Session";
import { displayTime } from "@/shared/time/time";
import { useLatestRequest } from "@/shared/http/lifecycle";

export type Preferences = components["schemas"]["AccountPreferences"];
const defaults: Preferences = { locale: "zh-TW", timeZone: "Asia/Taipei", revision: 0 };
const Context = createContext<{ preferences: Preferences; apply: (p: Preferences) => void }>({
  preferences: defaults,
  apply: () => {},
});
export function DisplayPreferencesProvider({ children }: { children: React.ReactNode }) {
  const { user, request, epoch } = useSession();
  const [saved, save] = useState<{ key: string; value: Preferences }>();
  const key = JSON.stringify([user?.userId, epoch]);
  const { run, cancel } = useLatestRequest();
  useEffect(() => {
    if (user)
      void run(
        (signal) =>
          request((api, s) => api.GET("/api/v1/me/preferences", { signal: s }), { signal }),
        (value) =>
          save((current) =>
            current?.key === key && current.value.revision > value.revision
              ? current
              : { key, value },
          ),
        () => {},
      );
    return cancel;
  }, [user, key, request, run, cancel]);
  return (
    <Context.Provider
      value={{
        preferences: saved?.key === key ? saved.value : defaults,
        apply: (value) => save({ key, value }),
      }}
    >
      {children}
    </Context.Provider>
  );
}
export function useDisplayPreferences() {
  return useContext(Context);
}
export function useDisplayTime() {
  const {
    preferences: { locale, timeZone },
  } = useDisplayPreferences();
  return useMemo(() => {
    if (locale === defaults.locale && timeZone === defaults.timeZone) return displayTime;
    const format = new Intl.DateTimeFormat(locale, {
      timeZone,
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
      hourCycle: "h23",
    });
    return (value: string) =>
      value && !value.startsWith("0001") && Number.isFinite(Date.parse(value))
        ? format.format(new Date(value))
        : displayTime(value);
  }, [locale, timeZone]);
}
