// M 币金额：金额后面带单位 M
export function fmtMoney(v: number | string | null | undefined): string {
  const n = Number(v || 0)
  const sign = n < 0 ? '-' : ''
  return sign + (Math.abs(n) / 100).toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 }) + '\u00a0M'
}

export function fmtDelta(v: number | string | null | undefined): string {
  const n = Number(v || 0)
  return (n > 0 ? '+' : '') + fmtMoney(n)
}
