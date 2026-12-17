// A router may decode a pathname again. Reject ambiguous separators,
// double encoding and controls before handing the path to application code.
export function sourceLinkPath(href, basePath = '/admin') {
  if (typeof href !== 'string' || typeof basePath !== 'string' ||
      !/^\/(?:[\w~-]+(?:\/[\w~-]+)*)?$/.test(basePath)) return '';
  const value = href.trim();
  const within = path => path === basePath || path.startsWith(basePath === '/' ? '/' : basePath + '/');
  const raw = value.split(/[?#]/, 1)[0];
  if (!within(raw) || raw.startsWith('//') || /[\\\s\x00-\x1f\x7f]/.test(value) ||
      /%(?![0-9a-f]{2})/i.test(value) || /%(?:2f|5c|25|0[0-9a-f]|1[0-9a-f]|7f)/i.test(raw)) return '';
  try {
    const url = new URL(value, 'https://source.invalid');
    if (url.origin !== 'https://source.invalid' || !within(url.pathname) || url.pathname.startsWith('//')) return '';
    return url.pathname + url.search + url.hash;
  } catch {
    return '';
  }
}
