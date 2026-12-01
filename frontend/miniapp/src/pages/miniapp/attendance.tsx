import { RouteContent } from "@/shell/RouteContent";
import { AttendanceRecordsView as Records } from "@/business/attendance/records/AttendanceRecordsView";
import { Shell } from "@/shell/Shell";

export default function Page() {
  return (
    <Shell title="出勤" workflow="attendance">
      <RouteContent label="正在開啟出勤紀錄……">
        <Records />
      </RouteContent>
    </Shell>
  );
}
