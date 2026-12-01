import { AttendanceApprovalsView as Review } from "@/business/attendance/approvals/AttendanceApprovalsView";
import { RouteContent } from "@/shell/RouteContent";
import { Shell } from "@/shell/Shell";

export default function Page() {
  return (
    <Shell title="審核" workflow="review">
      <RouteContent label="正在開啟審核……">
        <Review />
      </RouteContent>
    </Shell>
  );
}
