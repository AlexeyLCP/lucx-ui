const BLOCKED_SUPPORT_SCHEMES = new Set([
  'javascript:',
  'vbscript:',
  'data:',
  'file:',
  'blob:',
  'filesystem:',
  'about:',
]);

function hasAsciiControlChars(value: string): boolean {
  for (let i = 0; i < value.length; i++) {
    const code = value.charCodeAt(i);
    if (code <= 0x1f || code === 0x7f) {
      return true;
    }
  }
  return false;
}

export function sanitizeSupportUrl(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed || hasAsciiControlChars(trimmed)) return '';
  try {
    const parsed = new URL(trimmed);
    const scheme = parsed.protocol.toLowerCase();
    if (BLOCKED_SUPPORT_SCHEMES.has(scheme)) {
      return '';
    }
    if (scheme === 'http:' || scheme === 'https:') {
      return trimmed.toLowerCase().startsWith(`${scheme}//`) && parsed.hostname.length > 0
        ? trimmed
        : '';
    }
    if (scheme === 'mailto:' || scheme === 'tel:') {
      return parsed.pathname.trim().length > 0 ? trimmed : '';
    }
    // Match EnsureURLScheme: custom app deep links use <scheme>://target.
    if (trimmed.toLowerCase().startsWith(`${scheme}//`) && trimmed.length > scheme.length + 2) {
      return trimmed;
    }
    return '';
  } catch {
    return '';
  }
}
