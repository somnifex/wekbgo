export function getApiBaseUrl(): string {
  // Preserve reverse-proxy subpaths without a trailing slash.
  const base = (import.meta.env?.BASE_URL || '/').replace(/\/+$/, '');
  return base;
}
