import { liffStateURL } from "@/shared/navigation/liffState";
export function attendanceLaunchToken(search: string, origin: string, key: "leave" | "launch") {
  const params = new URLSearchParams(search);
  const token = params.get(key) || liffStateURL(params, origin)?.searchParams.get(key);
  return token && /^[a-f0-9]{64}$/.test(token) ? token : "";
}
