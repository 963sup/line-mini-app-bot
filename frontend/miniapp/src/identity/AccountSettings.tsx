import React, { useEffect, useState } from "react";
import type { components } from "@repo/api-client";
import Link from "next/link";
import { useSession } from "./Session";
import { useDisplayPreferences, type Preferences } from "./DisplayPreferences";
import { errorMessage, useLatestRequest } from "@/shared/http/lifecycle";
import { FormField } from "@/shared/FormField";
import { Input } from "@/shared/ui/input";
import { Textarea } from "@/shared/ui/textarea";
import { Button } from "@/shared/ui/button";
import { NativeSelect, NativeSelectOption } from "@/shared/ui/native_select";

type Profile = components["schemas"]["OwnProfile"];
export function AccountSettings() {
  const { request } = useSession(),
    { apply } = useDisplayPreferences();
  const [profile, setProfile] = useState<Profile | null>(null),
    [preferences, setPreferences] = useState<Preferences | null>(null);
  const [message, setMessage] = useState(""),
    [pending, setPending] = useState(false),
    [attempt, setAttempt] = useState(0);
  const { run, cancel } = useLatestRequest();
  useEffect(() => {
    void run(
      (signal) =>
        Promise.all([
          request((api, s) => api.GET("/api/v1/me/profile", { signal: s }), { signal }),
          request((api, s) => api.GET("/api/v1/me/preferences", { signal: s }), { signal }),
        ]),
      ([p, f]) => {
        setProfile(p);
        setPreferences(f);
        setMessage("");
      },
      (e) => setMessage(errorMessage(e)),
    );
    return cancel;
  }, [request, run, cancel, attempt]);
  const reload = (
    <Button type="button" disabled={pending} onClick={() => setAttempt((v) => v + 1)}>
      重新載入設定
    </Button>
  );
  if (!profile || !preferences)
    return (
      <div role="status">
        {message || "正在載入設定…"}
        {message && reload}
      </div>
    );
  return (
    <section className="grid gap-6">
      <form
        className="grid gap-3"
        onSubmit={async (event) => {
          event.preventDefault();
          if (pending) return;
          setPending(true);
          const { revision, ...fields } = profile;
          try {
            const p = await request((api, signal) =>
              api.PUT("/api/v1/me/profile", {
                body: { ...fields, expectedRevision: revision },
                signal,
              }),
            );
            setProfile(p);
            setMessage("已儲存個人檔案。");
          } catch (e) {
            setMessage(errorMessage(e));
          } finally {
            setPending(false);
          }
        }}
      >
        <h2>個人檔案</h2>
        <FormField>
          帳號名稱
          <Input
            required
            value={profile.handle}
            maxLength={39}
            pattern="[a-z0-9]+(-[a-z0-9]+)*"
            onChange={(e) => setProfile({ ...profile, handle: e.target.value })}
          />
        </FormField>
        <FormField>
          公開顯示名稱
          <Input
            required
            maxLength={120}
            value={profile.displayName}
            onChange={(e) => setProfile({ ...profile, displayName: e.target.value })}
          />
        </FormField>
        <FormField>
          自我介紹
          <Textarea
            maxLength={1000}
            value={profile.bio}
            onChange={(e) => setProfile({ ...profile, bio: e.target.value })}
          />
        </FormField>
        <label>
          <input
            type="checkbox"
            checked={profile.visible}
            onChange={(e) => setProfile({ ...profile, visible: e.target.checked })}
          />{" "}
          向已登入者顯示個人檔案與協作署名
        </label>
        <Button type="submit" disabled={pending}>
          儲存個人檔案
        </Button>
      </form>
      <form
        className="grid gap-3"
        onSubmit={async (event) => {
          event.preventDefault();
          if (pending) return;
          setPending(true);
          try {
            const f = await request((api, signal) =>
              api.PATCH("/api/v1/me/preferences", {
                body: {
                  expectedRevision: preferences.revision,
                  locale: preferences.locale,
                  timeZone: preferences.timeZone,
                },
                signal,
              }),
            );
            setPreferences(f);
            apply(f);
            setMessage("已儲存顯示偏好。");
          } catch (e) {
            setMessage(errorMessage(e));
          } finally {
            setPending(false);
          }
        }}
      >
        <h2>顯示偏好</h2>
        <FormField>
          日期與時間格式
          <NativeSelect
            value={preferences.locale}
            onChange={(e) =>
              setPreferences({ ...preferences, locale: e.target.value as Preferences["locale"] })
            }
          >
            <NativeSelectOption value="zh-TW">繁體中文</NativeSelectOption>
            <NativeSelectOption value="en-US">English (US)</NativeSelectOption>
          </NativeSelect>
        </FormField>
        <FormField>
          顯示時區
          <Input
            required
            value={preferences.timeZone}
            list="display-time-zones"
            onChange={(e) => setPreferences({ ...preferences, timeZone: e.target.value })}
          />
        </FormField>
        <datalist id="display-time-zones">
          {["Asia/Taipei", "Asia/Tokyo", "Europe/London", "America/New_York", "UTC"].map((zone) => (
            <option key={zone} value={zone} />
          ))}
        </datalist>
        <Button type="submit" disabled={pending}>
          儲存顯示偏好
        </Button>
      </form>
      {message && (
        <div role="status">
          {message} {reload}
        </div>
      )}
      {profile.visible && profile.handle && (
        <Link
          href={{ pathname: "/miniapp", query: { section: "account", handle: profile.handle } }}
        >
          開啟公開檔案
        </Link>
      )}
    </section>
  );
}
