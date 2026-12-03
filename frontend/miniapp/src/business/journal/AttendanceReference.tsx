import { useEffect, useState } from "react";
import { listMemberGroups } from "@/business/group/memberGroups";
import type { Request } from "@/identity/Session";
import { Button } from "@/shared/ui/button";
import { FormField } from "@/shared/FormField";
import { NativeSelect, NativeSelectOption } from "@/shared/ui/native_select";
import { Status } from "@/shared/Status";
import { useLatestRequest } from "@/shared/http/lifecycle";
import { collect } from "./pagination";

type Option = { id: string; name: string };

export function AttendanceReference({ request, date }: { request: Request; date: string }) {
  const lookup = useLatestRequest();
  const groupsRead = useLatestRequest();
  const [groups, setGroups] = useState<Option[] | null>(null);
  const [group, setGroup] = useState("");
  const [notice, setNotice] = useState("");
  const [groupNotice, setGroupNotice] = useState("");
  function open() {
    setGroupNotice("正在讀取群組……");
    void groupsRead.run(
      (signal) => collect((cursor) => listMemberGroups(request, signal, cursor || undefined)),
      (items) => {
        setGroups(items);
        setGroupNotice(items.length ? "" : "目前沒有可查詢的群組。");
      },
      () => setGroupNotice("暫時無法載入群組，可重試或繼續填寫。"),
    );
  }
  useEffect(() => {
    setNotice("");
    if (!group || !date) return;
    setNotice("正在查詢出勤參考……");
    void lookup.run(
      (signal) =>
        request(
          (c, s) =>
            c.GET("/api/v1/attendance/daily-headcount", {
              signal: s,
              params: { query: { group, date } },
            }),
          { signal },
        ),
      (data) =>
        setNotice(
          `當日開始班次：${data.count} 人（僅供參考，更新於 ${new Date(data.asOf).toLocaleString("zh-TW", { timeZone: "Asia/Taipei" })}）`,
        ),
      () => setNotice("暫時無法取得出勤資料，仍可繼續填寫。"),
    );
    return lookup.cancel;
  }, [request, date, group, lookup.run, lookup.cancel]);
  return (
    <div className="grid gap-2">
      {groups === null ? (
        <Button type="button" variant="outline" onClick={open}>
          查看出勤參考（選填）
        </Button>
      ) : (
        groups.length > 0 && (
          <FormField>
            出勤參考群組{" "}
            <NativeSelect value={group} onChange={(event) => setGroup(event.target.value)}>
              <NativeSelectOption value="">不顯示出勤參考</NativeSelectOption>
              {groups.map((item) => (
                <NativeSelectOption key={item.id} value={item.id}>
                  {item.name || item.id}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </FormField>
        )
      )}
      {(groupNotice || notice) && <Status role="status">{groupNotice || notice}</Status>}
    </div>
  );
}
