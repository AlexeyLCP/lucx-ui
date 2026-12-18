const ALLOWED_SUPPORT_SCHEMES = new Set(['http:', 'https:', 'mailto:', 'tg:']);

export function sanitizeSupportUrl(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) return '';
  try {
    const parsed = new URL(trimmed);
    if (!ALLOWED_SUPPORT_SCHEMES.has(parsed.protocol.toLowerCase())) {
      return '';
    }
    return trimmed;
  } catch {
    return '';
  }
}
