import { TeamPeople } from "./TeamPeople";
import type { components } from "@repo/api-client";
import type { ReactNode } from "react";
import { AuditPanel, AuditTab } from "@/shared/AuditTab";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/shared/ui/tabs";

type Props = {
  teamId: string;
  name: string;
  management: string;
  auditStatus?: components["schemas"]["TeamAuditHistoryStatus"];
  hierarchy?: ReactNode;
  repositories?: ReactNode;
};

export function TeamSummary({
  teamId,
  name,
  management,
  auditStatus,
  hierarchy,
  repositories,
}: Props) {
  return (
    <details>
      <summary className="cursor-pointer break-words py-2">{name}</summary>
      <Tabs defaultValue="overview">
        <TabsList aria-label={`${name}團隊功能`}>
          <TabsTrigger value="overview">團隊資料</TabsTrigger>
          <TabsTrigger value="people">成員</TabsTrigger>
          {repositories && <TabsTrigger value="repositories">儲存庫</TabsTrigger>}
          {hierarchy && <TabsTrigger value="hierarchy">階層</TabsTrigger>}
          {auditStatus === "unavailable" && <AuditTab />}
        </TabsList>
        <TabsContent value="people">
          <TeamPeople key={teamId} teamId={teamId} />
        </TabsContent>
        <TabsContent value="overview">
          {management}
          <p>團隊 ID：{teamId}</p>
        </TabsContent>
        {repositories && <TabsContent value="repositories">{repositories}</TabsContent>}
        {hierarchy && <TabsContent value="hierarchy">{hierarchy}</TabsContent>}
        {auditStatus === "unavailable" && <AuditPanel scope={name} />}
      </Tabs>
    </details>
  );
}
