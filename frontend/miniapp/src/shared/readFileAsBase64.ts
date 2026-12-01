export function readFileAsBase64(file: File, readError = "無法讀取檔案。"): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new window.FileReader();
    reader.onload = () => resolve(String(reader.result).split(",")[1]);
    reader.onerror = () => reject(new Error(readError));
    reader.readAsDataURL(file);
  });
}
