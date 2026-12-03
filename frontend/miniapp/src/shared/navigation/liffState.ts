export function liffStateURL(params: URLSearchParams, origin: string): URL | undefined {
  const state = params.get("liff.state");
  if (!state) return;
  try {
    return new URL(state, origin);
  } catch {
    return;
  }
}
