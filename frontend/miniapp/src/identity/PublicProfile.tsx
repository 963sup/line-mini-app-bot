import React, { useEffect, useState } from "react";
import type { components } from "@repo/api-client";
import Link from "next/link";
import { useSession } from "./Session";
import { useLatestRequest, errorMessage } from "@/shared/http/lifecycle";
import { PagePanel } from "@/shared/PagePanel";
export function PublicProfile({ handle }: { handle: string }) {
  const { request } = useSession(),
    { run, cancel } = useLatestRequest();
  const [profile, setProfile] = useState<components["schemas"]["PublicProfile"] | null>(null),
    [error, setError] = useState("");
  useEffect(() => {
    void run(
      (signal) =>
        request(
          (api, s) =>
            api.GET("/api/v1/profiles/{handle}", { params: { path: { handle } }, signal: s }),
          { signal },
        ),
      (value) => {
        setProfile(value);
        setError("");
      },
      (e) => {
        setProfile(null);
        setError(errorMessage(e));
      },
    );
    return cancel;
  }, [handle, request, run, cancel]);
  return (
    <PagePanel heading={profile?.displayName || "個人檔案"}>
      {profile ? (
        <>
          <p>@{profile.handle}</p>
          <p>{profile.bio}</p>
        </>
      ) : (
        <p role="status">{error || "正在讀取個人檔案…"}</p>
      )}
      <Link href="/miniapp?section=account">返回個人設定</Link>
    </PagePanel>
  );
}
