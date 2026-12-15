// 模型长度（token 数）的写法：能写 1m、1.05m、128k 或者直接写数字；空为不设。第三方接口的模型目录、官方账号的模型长度都用它。

const UNITS: Record<string, number> = { k: 1e3, m: 1e6 }

/** 显示成 1m、1.05m、272k；不设（0）为空 */
export const tokensText = (n: number) => {
  if (!n) return ''
  if (n >= 1e6 && n % 1e4 === 0) return `${n / 1e6}m`
  if (n % 1e3 === 0) return `${n / 1e3}k`
  return String(n)
}

/** 读写的长度：空为 0（不设）；写得不对为 null */
export const parseTokens = (text: string): number | null => {
  const raw = text.trim().toLowerCase().replace(/[,_\s]/g, '')
  if (!raw) return 0
  const hit = /^(\d+(?:\.\d+)?)([km]?)$/.exec(raw)
  return hit ? Math.round(Number(hit[1]) * (UNITS[hit[2] ?? ''] ?? 1)) : null
}

/** 列表里的简短写法（1M、128K） */
export const compactTokens = (n: number) =>
  new Intl.NumberFormat(undefined, { notation: 'compact', maximumFractionDigits: 2 }).format(n)
