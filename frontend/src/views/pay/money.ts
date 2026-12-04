import { useI18n } from 'vue-i18n'

export const MINOR_UNITS = 100

// M 币金额：金额后面带单位 M
export const useMoney = () => {
  const { locale } = useI18n()
  return (v: number | string | null | undefined) => {
    const n = Number(v || 0)
    const sign = n < 0 ? '-' : ''
    return sign + (Math.abs(n) / MINOR_UNITS).toLocaleString(locale.value, { minimumFractionDigits: 2, maximumFractionDigits: 2 }) + '\u00a0M'
  }
}

export const parseMoney = (text: string): number | null => {
  const s = text.trim().replace(/,/g, '')
  if (!/^[+-]?\d+(\.\d{1,2})?$/.test(s)) return null
  return Math.round(Number(s) * MINOR_UNITS)
}
