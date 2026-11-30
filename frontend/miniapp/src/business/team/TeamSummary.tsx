import { TeamPeople } from "./TeamPeople";
import type { components } from "@repo/api-client";
import { AuditPanel, AuditTab } from "@/shared/AuditTab";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/shared/ui/tabs";

type Props = {
  teamId: string;
  name: string;
  management: string;
  auditStatus?: components["schemas"]["AuditHistoryStatus"];
};

export function TeamSummary({ teamId, name, management, auditStatus }: Props) {
  return (
    <details>
      <summary className="cursor-pointer break-words py-2">{name}</summary>
      <Tabs defaultValue="overview">
        <TabsList aria-label={`${name}團隊功能`}>
          <TabsTrigger value="overview">團隊資料</TabsTrigger>
          <TabsTrigger value="people">成員</TabsTrigger>
          {auditStatus === "unavailable" && <AuditTab />}
        </TabsList>
        <TabsContent value="people">
          <TeamPeople key={teamId} teamId={teamId} />
        </TabsContent>
        <TabsContent value="overview">
          {management}
          <p>團隊 ID：{teamId}</p>
        </TabsContent>
        {auditStatus === "unavailable" && <AuditPanel scope={name} />}
      </Tabs>
    </details>
  );
}
