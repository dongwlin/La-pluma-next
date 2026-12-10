export function normalizeStageTimes(value: unknown): string {
  const text = typeof value === 'number' && Number.isFinite(value)
    ? String(value)
    : typeof value === 'string'
      ? value.trim()
      : '';
  if (!text) return '';
  const parsed = Number(text);
  return parsed <= 0 ? '' : text;
}
