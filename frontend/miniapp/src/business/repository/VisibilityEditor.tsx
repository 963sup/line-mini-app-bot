import { useState } from "react";
import type { components } from "@repo/api-client";
import { useSession } from "@/identity/Session";
import { PagePanel } from "@/shared/PagePanel";
import { FormField } from "@/shared/FormField";
import { Button } from "@/shared/ui/button";
import { NativeSelect, NativeSelectOption } from "@/shared/ui/native_select";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/shared/ui/alert_dialog";
import { errorMessage, useLatestRequest } from "@/shared/http/lifecycle";

type Settings = components["schemas"]["RepositoryVisibilitySettings"];
type Visibility = Settings["visibility"];
const labels: Record<Visibility, string> = {
  private: "私人",
  internal: "企業內部",
  public: "公開",
};
const impact: Record<Visibility, string> = {
  private: "只有具有效庫權的帳戶能開啟總覽。先前已取得的副本無法撤回。",
  internal: "同企業下有效組織成員可讀取總覽及標籤。先前已取得的副本無法撤回。",
  public:
    "任何人都可看見庫名稱、網址與標籤，Explore 也能列出此庫。地址、群聊、出勤及其他受保護資料仍須獨立授權。",
};

export function VisibilityEditor({
  id,
  onChanged,
}: {
  id: string;
  onChanged: (version: number) => void;
}) {
  const { request } = useSession();
  const { run } = useLatestRequest();
  const [settings, setSettings] = useState<Settings>();
  const [value, setValue] = useState<Visibility>("private");
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");

  function save(settings: Settings) {
    setSettings(settings);
    setValue(settings.visibility);
    setBusy(false);
  }

  function load() {
    setBusy(true);
    setMessage("");
    void run(
      (signal) =>
        request(
          (api, s) =>
            api.GET("/api/v1/repositories/{id}/visibility", {
              params: { path: { id } },
              signal: s,
            }),
          { signal },
        ),
      save,
      (error) => {
        setSettings(undefined);
        setBusy(false);
        setMessage(errorMessage(error) || "無法讀取可見性設定。");
      },
    );
  }

  function change() {
    if (!settings || busy || value === settings.visibility) return;
    const body = {
      visibility: value,
      expectedVersion: settings.version,
      expectedEnterpriseAudienceRevision: settings.enterpriseAudienceRevision,
    };
    setBusy(true);
    setMessage("");
    void run(
      (signal) =>
        request(
          (api, s) =>
            api.PATCH("/api/v1/repositories/{id}/visibility", {
              params: { path: { id } },
              body,
              signal: s,
            }),
          { signal },
        ),
      (result) => {
        save(result);
        setMessage("已更新可見性。");
        onChanged(result.version);
      },
      (error) => {
        setSettings(undefined);
        setBusy(false);
        setMessage(errorMessage(error) || "請重新讀取目前設定。");
      },
    );
  }

  return (
    <PagePanel heading="儲存庫可見性">
      {!settings && (
        <Button variant="outline" disabled={busy} onClick={load}>
          讀取可見性設定
        </Button>
      )}
      {settings && (
        <div className="grid gap-2">
          <p>目前為「{labels[settings.visibility]}」。</p>
          <FormField>
            可見性
            <NativeSelect
              value={value}
              disabled={busy}
              onChange={(event) => setValue(event.target.value as Visibility)}
            >
              <NativeSelectOption value="private">私人</NativeSelectOption>
              {settings.enterpriseAudienceRevision > 0 && (
                <NativeSelectOption value="internal">企業內部</NativeSelectOption>
              )}
              <NativeSelectOption value="public">公開</NativeSelectOption>
            </NativeSelect>
          </FormField>
          <AlertDialog open={confirmOpen} onOpenChange={setConfirmOpen}>
            <AlertDialogTrigger
              render={<Button disabled={busy || settings.visibility === value} />}
            >
              變更可見性
            </AlertDialogTrigger>
            <AlertDialogContent>
              <AlertDialogHeader>
                <AlertDialogTitle>變更為「{labels[value]}」？</AlertDialogTitle>
                <AlertDialogDescription>{impact[value]}</AlertDialogDescription>
              </AlertDialogHeader>
              <AlertDialogFooter>
                <AlertDialogCancel>取消</AlertDialogCancel>
                <AlertDialogAction
                  onClick={() => {
                    setConfirmOpen(false);
                    change();
                  }}
                >
                  確認變更
                </AlertDialogAction>
              </AlertDialogFooter>
            </AlertDialogContent>
          </AlertDialog>
        </div>
      )}
      {message && <p role="status">{message}</p>}
    </PagePanel>
  );
}
