import { noContent } from "@/shared/http/noContent";
import { useRef, useState } from "react";
import { useSession } from "@/identity/Session";
import { ResourceAction } from "@/shared/ResourceAction";
import { FormField } from "@/shared/FormField";
import { Input } from "@/shared/ui/input";
import { NativeSelect, NativeSelectOption } from "@/shared/ui/native_select";

export function CreateRepository({ actor, open }: { actor: string; open: (id: string) => void }) {
  const { request } = useSession();
  const created = useRef("");
  const [org, setOrg] = useState(false);
  return (
    <ResourceAction
      label="建立儲存庫"
      onChanged={() => open(created.current)}
      execute={(data, signal) => {
        if (!data.has("repositoryId"))
          data.set("repositoryId", crypto.randomUUID().replaceAll("-", ""));
        const id = String(data.get("repositoryId"));
        created.current = id;
        return request(
          (api, s) =>
            api
              .PUT("/api/v1/repositories/{id}", {
                signal: s,
                params: { path: { id } },
                body: {
                  name: String(data.get("name")).trim(),
                  slug: String(data.get("slug")),
                  ownerType: data.get("owner") === "organization" ? "ORGANIZATION" : "USER",
                  ownerId:
                    data.get("owner") === "organization"
                      ? String(data.get("organizationId")).trim()
                      : actor,
                },
              })
              .then(noContent),
          { signal },
        );
      }}
    >
      <FormField>
        儲存庫名稱
        <Input name="name" required maxLength={120} />
      </FormField>
      <FormField>
        網址名稱
        <Input
          name="slug"
          required
          maxLength={63}
          pattern="[a-z0-9]+(-[a-z0-9]+)*"
          autoCapitalize="none"
          spellCheck={false}
          aria-describedby="repository-slug-help"
        />
        <span id="repository-slug-help">使用小寫英文字母、數字及單一連字號分隔。</span>
      </FormField>
      <FormField>
        所有者
        <NativeSelect
          name="owner"
          value={org ? "organization" : "user"}
          onChange={(e) => setOrg(e.target.value === "organization")}
        >
          <NativeSelectOption value="user">我自己</NativeSelectOption>
          <NativeSelectOption value="organization">我管理的組織</NativeSelectOption>
        </NativeSelect>
      </FormField>
      {org && (
        <FormField>
          組織 ID
          <Input name="organizationId" required />
        </FormField>
      )}
    </ResourceAction>
  );
}

export function RepositoryNameEditor({
  repository,
  onChanged,
}: {
  repository: { id: string; name: string; slug: string; version: number };
  onChanged: () => void;
}) {
  const { request } = useSession();
  return (
    <ResourceAction
      label="更新儲存庫名稱"
      onChanged={onChanged}
      execute={(data, signal) =>
        request(
          (api, s) =>
            api.PATCH("/api/v1/repositories/{id}/name", {
              signal: s,
              params: { path: { id: repository.id } },
              body: {
                name: String(data.get("name")).trim(),
                slug: String(data.get("slug")),
                expectedVersion: repository.version,
              },
            }),
          { signal },
        )
      }
    >
      <FormField>
        新名稱
        <Input name="name" defaultValue={repository.name} required maxLength={120} />
      </FormField>
      <FormField>
        新網址名稱
        <Input name="slug" defaultValue={repository.slug} required maxLength={63} pattern="[a-z0-9]+(-[a-z0-9]+)*" />
      </FormField>
      <p className="text-sm text-muted-foreground">原連結會保留，開啟時仍會檢查存取權。</p>
    </ResourceAction>
  );
}

export function RepositoryChat({ id, onChanged }: { id: string; onChanged: () => void }) {
  const { request } = useSession();
  const [current, setCurrent] = useState("");
  return (
    <>
      <ResourceAction
        label="查詢儲存庫連結"
        onChanged={() => {}}
        execute={(_, signal) =>
          request(
            (api, s) =>
              api.GET("/api/v1/repositories/{id}/line-binding", {
                params: { path: { id } },
                signal: s,
              }),
            { signal },
          ).then((value) => setCurrent(value.groupId || "尚未連結"))
        }
      >
        {current && <p>{current}</p>}
      </ResourceAction>
      <ResourceAction
        key={id}
        label="更新儲存庫聊天室"
        onChanged={() => {
          setCurrent("");
          onChanged();
        }}
        execute={(data, signal) => {
          if (!data.has("requestId"))
            data.set(
              "requestId",
              (data.get("action") === "link" && String(data.get("approval") || "").trim()) ||
                crypto.randomUUID(),
            );
          return request(
            (api, s) =>
              api
                .PUT("/api/v1/repositories/{id}/line-binding", {
                  signal: s,
                  params: { path: { id } },
                  body: {
                    action: data.get("action") === "unlink" ? "unlink" : "link",
                    requestId: String(data.get("requestId")),
                    groupId: String(data.get("groupId")).trim(),
                  },
                })
                .then(noContent),
            { signal },
          );
        }}
      >
        <FormField>
          聊天室核准的申請編號（分人連結時填寫）
          <Input name="approval" />
        </FormField>
        <FormField>
          LINE 群組 ID
          <Input
            defaultValue={
              typeof window !== "undefined"
                ? new URLSearchParams(window.location.search).get("setupGroup") || ""
                : ""
            }
            name="groupId"
            required
            pattern="C[0-9a-f]{32}"
          />
        </FormField>
        <FormField>
          聊天室操作
          <NativeSelect name="action">
            <NativeSelectOption value="link">連結聊天室</NativeSelectOption>
            <NativeSelectOption value="unlink">解除連結</NativeSelectOption>
          </NativeSelect>
        </FormField>
      </ResourceAction>
    </>
  );
}
