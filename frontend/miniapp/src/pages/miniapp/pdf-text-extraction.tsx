import { Shell } from "@/shell/Shell";
import { PDFTextExtraction } from "@/business/pdf-text-extraction/PDFTextExtraction";

export default function PDFTextExtractionPage() {
  return (
    <Shell title="PDF 擷取" workflow="pdf-text-extraction">
      <PDFTextExtraction />
    </Shell>
  );
}
