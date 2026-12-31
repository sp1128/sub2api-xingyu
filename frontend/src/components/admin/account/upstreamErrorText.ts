/** 脱敏上游错误文本：去掉 token/密钥形态串并截断，卡片与抽屉共用。 */
export function sanitizeUpstreamErrorText(text: string | null | undefined, maxLength = 300): string {
  if (!text) return ''
  const cleaned = text
    .replace(/Bearer\s+[A-Za-z0-9._~+/=-]+/gi, 'Bearer ***')
    .replace(/\bsk-[A-Za-z0-9_-]{8,}\b/g, 'sk-***')
    .replace(/((?:api[_-]?key|access[_-]?token|refresh[_-]?token|password|secret)["'\s:=]+)[^\s"',}]+/gi, '$1***')
    .replace(/\s+/g, ' ')
    .trim()
  return cleaned.length > maxLength ? `${cleaned.slice(0, maxLength)}…` : cleaned
}

/** 今日零点（本地时区）ISO，与卡片「今日上游错误」计数口径对齐。 */
export function todayStartISO(now = new Date()): string {
  const start = new Date(now)
  start.setHours(0, 0, 0, 0)
  return start.toISOString()
}
