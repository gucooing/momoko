import { i18n } from '@passport/locales'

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

// 人民币金额（分，赞助页的成本）：按界面语言写货币符号，整元不带小数
export function fmtYuan(v: number | string | null | undefined): string {
  const n = Number(v || 0)
  return (n / 100).toLocaleString(i18n.global.locale.value, {
    style: 'currency',
    currency: 'CNY',
    minimumFractionDigits: n % 100 ? 2 : 0,
    maximumFractionDigits: 2,
  })
}
