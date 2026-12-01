import { Shell } from "../../shell/Shell";
import { RepositoryView } from "../../business/repository/RepositoryView";

export default function Page() {
  return (
    <Shell title="儲存庫" workflow="repositories">
      <RepositoryView />
    </Shell>
  );
}
