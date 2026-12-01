import { ExploreView } from "@/business/explore/ExploreView";
import { Shell } from "@/shell/Shell";

export default function Page() {
  return (
    <Shell title="探索儲存庫" workflow="explore">
      <ExploreView />
    </Shell>
  );
}
