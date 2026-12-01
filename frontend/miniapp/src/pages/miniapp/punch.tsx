import { Shell } from "../../shell/Shell";
import { AttendancePunchView } from "../../business/attendance/punch/AttendancePunchView";
export default function Page() {
  return (
    <Shell title="打卡" workflow="punch">
      <AttendancePunchView />
    </Shell>
  );
}
