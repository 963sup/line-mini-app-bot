import { View } from "@/business/explore/View";
import { Shell } from "@/shell/Shell";

export default function Page() {
  return (
    <Shell title="探索儲存庫" workflow="explore">
      <View />
    </Shell>
  );
}
