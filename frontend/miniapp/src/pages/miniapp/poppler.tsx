import { Shell } from "@/shell/Shell";
import { PDFTextExtraction } from "@/business/object/PDFTextExtraction";

export default function Page() {
  return (
    <Shell title="PDF 擷取" workflow="poppler">
      <PDFTextExtraction />
    </Shell>
  );
}
