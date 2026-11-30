import { useState } from "react";
import { useSession } from "@/identity/Session";
import { ResourceAction } from "@/shared/ResourceAction";
import { FormField } from "@/shared/FormField";
import { Input } from "@/shared/ui/input";
import { NativeSelect, NativeSelectOption } from "@/shared/ui/native_select";

export function GroupBindingRequest({ group }: { group: string }) {
  const { request } = useSession();
  const [action, setAction] = useState<"request" | "approve">("request");
  const [result, setResult] = useState("");
  return (
    <details>
      <summary>申請或核准跨人員連結</summary>
      <ResourceAction
        label={action === "request" ? "提出連結申請" : "以聊天室設定人核准"}
        onChanged={() => {}}
        execute={(data, signal) => {
          const kind = String(data.get("kind")) as "team" | "repository";
          const target = String(data.get("target")).trim();
          if (!data.get("code")) data.set("code", crypto.randomUUID());
          const code = String(data.get("code")).trim();
          setResult("");
          return request(
            async (api, s) => {
              const response = await api.PUT("/api/v1/groups/{id}/binding-requests/{requestId}", {
                params: { path: { id: group, requestId: code } },
                body: { action, kind, target },
                signal: s,
              });
              return { ...response, data: response.response.status === 204 ? null : undefined };
            },
            { signal },
          ).then(() =>
            setResult(
              action === "request"
                ? `請將申請編號 ${code}、資源類型與 ID 私下交給聊天室設定人。`
                : `聊天室已同意。請資源管理者在 24 小時有效期間內使用申請編號 ${code} 完成連結。`,
            ),
          );
        }}
      >
        <FormField>
          操作
          <NativeSelect
            name="approvalAction"
            value={action}
            onChange={(e) => {
              setResult("");
              setAction(e.target.value as "request" | "approve");
            }}
          >
            <NativeSelectOption value="request">提出申請</NativeSelectOption>
            <NativeSelectOption value="approve">聊天室核准</NativeSelectOption>
          </NativeSelect>
        </FormField>
        <FormField>
          資源類型
          <NativeSelect name="kind">
            <NativeSelectOption value="team">團隊</NativeSelectOption>
            <NativeSelectOption value="repository">儲存庫</NativeSelectOption>
          </NativeSelect>
        </FormField>
        <FormField>
          資源 ID
          <Input name="target" required maxLength={36} />
        </FormField>
        {action === "approve" && (
          <FormField>
            申請編號
            <Input name="code" required />
          </FormField>
        )}
      </ResourceAction>
      {result && <p role="status">{result}</p>}
    </details>
  );
}
