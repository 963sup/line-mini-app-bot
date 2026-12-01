import { AttendanceCorrectionsView as Correction } from "@/business/attendance/corrections/AttendanceCorrectionsView";
import { AttendanceRecordsView as Records } from "@/business/attendance/records/AttendanceRecordsView";
import { RouteContent } from "@/shell/RouteContent";
import { Shell } from "@/shell/Shell";
import { useRouter } from "next/router";

export default function Page() {
  const selected = typeof useRouter().query.record === "string";
  return (
    <Shell title="更正" workflow="correction">
      <RouteContent label="正在開啟更正……">
        {selected ? <Correction mode="correction" /> : <Records />}
      </RouteContent>
    </Shell>
  );
}
