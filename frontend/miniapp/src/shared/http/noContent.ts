export function noContent<T extends { response: Response }>(result: T) {
  return { ...result, data: result.response.status === 204 ? null : undefined };
}
