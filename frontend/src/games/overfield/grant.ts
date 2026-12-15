// 开放空间「获取物品」操作（player.items.*）的参数：全部（这些种类的物品都补到最大数量）或指定物品与数量。
// 管理端与用户通行证的表单共用这里的种类、名称与取数、选择的逻辑，界面各自写。
import { computed, onScopeDispose, ref, watch } from 'vue'
import type { Item, ItemNum } from '@/types/v1/overfield/types'
import type { ItemNames } from './items'

/** 各操作可以发放的物品种类（Item.type），与服务端 pkg/mgp/overfield 的 itemTypes 一致。 */
const ITEM_TYPES: Record<string, string[]> = {
  'player.items.character': ['Card', 'Fragment', 'CharacterBadge'],
  'player.items.equip': ['Weapon', 'Armor', 'Poster', 'Inscription'],
  'player.items.outfit': ['Fashion', 'Umbrella', 'Badge', 'Head', 'AvatarFrame', 'Pendant', 'PhoneCase', 'WallPaper', 'Expression'],
  'player.items.currency': ['Currency', 'PlayerExp'],
  'player.items.material': [
    'Material',
    'StrengthStone',
    'ExpBook',
    'DyeStuff',
    'MoonStone',
    'Vitality',
    'Energy',
    'Agentia',
    'TeleportKey',
    'IntimacyGift',
    'Item',
    'Gift',
  ],
  'player.items.life': ['Food', 'Fish', 'Recipe', 'Baitbox'],
  'player.items.furniture': ['Furniture'],
  'player.items.collection': ['Collection', 'MusicNote', 'TreasureMap'],
  'player.items.pet': ['Pet', 'Catcher', 'PetMmaterials', 'PetGrid'],
  'player.items.card': ['MonthlyCard', 'BattlePassCard', 'MonthlyGiftCard', 'BattlePassGiftCard'],
  'player.items.unlock': ['UnlockItem', 'UnlockAbilityItem', 'AbilityItem'],
}

/** 「获取物品」操作可以发放的种类；其他操作为空。 */
export const itemTypesOf = (operation: string): string[] => ITEM_TYPES[operation] ?? []

/** 种类名称：简体、繁体、英文。 */
const TYPE_NAMES: Record<string, [string, string, string]> = {
  Card: ['角色', '角色', 'Characters'],
  Fragment: ['晋升凭证', '晉升憑證', 'Promotion tokens'],
  CharacterBadge: ['纪念章', '紀念章', 'Anniversary badges'],
  Weapon: ['武器', '武器', 'Weapons'],
  Armor: ['防护模块', '防護模組', 'Armor modules'],
  Poster: ['映像', '映像', 'Posters'],
  Inscription: ['武器配件', '武器配件', 'Weapon parts'],
  Fashion: ['时装', '時裝', 'Outfits'],
  Umbrella: ['伞', '傘', 'Umbrellas'],
  Badge: ['徽章', '徽章', 'Badges'],
  Head: ['头像', '頭像', 'Avatars'],
  AvatarFrame: ['头像框', '頭像框', 'Avatar frames'],
  Pendant: ['挂坠', '掛墜', 'Pendants'],
  PhoneCase: ['手机外观', '手機外觀', 'Phone cases'],
  WallPaper: ['手机壁纸', '手機桌布', 'Wallpapers'],
  Expression: ['聊天表情', '聊天表情', 'Stickers'],
  Currency: ['货币', '貨幣', 'Currencies'],
  PlayerExp: ['玩家经验', '玩家經驗', 'Player EXP'],
  Material: ['材料', '材料', 'Materials'],
  StrengthStone: ['强化材料', '強化材料', 'Upgrade materials'],
  ExpBook: ['能量饮料', '能量飲料', 'Energy drinks'],
  DyeStuff: ['染色剂', '染色劑', 'Dyes'],
  MoonStone: ['星符', '星符', 'Star charms'],
  Vitality: ['体力药剂', '體力藥劑', 'Stamina potions'],
  Energy: ['精力药水', '精力藥水', 'Vigor potions'],
  Agentia: ['效果药水', '效果藥水', 'Effect potions'],
  TeleportKey: ['空间钥匙', '空間鑰匙', 'Space keys'],
  IntimacyGift: ['好友礼物', '好友禮物', 'Friend gifts'],
  Item: ['道具与动作', '道具與動作', 'Items and emotes'],
  Gift: ['礼包', '禮包', 'Gift packs'],
  Food: ['料理', '料理', 'Dishes'],
  Fish: ['鱼', '魚', 'Fish'],
  Recipe: ['配方', '配方', 'Recipes'],
  Baitbox: ['鱼饵箱', '魚餌箱', 'Bait boxes'],
  Furniture: ['家具', '傢俱', 'Furniture'],
  Collection: ['收集品', '收集品', 'Collectibles'],
  MusicNote: ['乐谱', '樂譜', 'Sheet music'],
  TreasureMap: ['藏宝图', '藏寶圖', 'Treasure maps'],
  Pet: ['宠物', '寵物', 'Pets'],
  Catcher: ['捕捉器', '捕捉器', 'Catchers'],
  PetMmaterials: ['宠物材料', '寵物材料', 'Pet materials'],
  PetGrid: ['仓库扩容', '倉庫擴容', 'Storage expansion'],
  MonthlyCard: ['月卡激活卡', '月卡啟用卡', 'Monthly card'],
  BattlePassCard: ['通行证激活卡', '通行證啟用卡', 'Battle pass card'],
  MonthlyGiftCard: ['月卡赠送卡', '月卡贈送卡', 'Monthly card (gift)'],
  BattlePassGiftCard: ['通行证赠送卡', '通行證贈送卡', 'Battle pass card (gift)'],
  UnlockItem: ['功能', '功能', 'Features'],
  UnlockAbilityItem: ['能力', '能力', 'Abilities'],
  AbilityItem: ['能力效果', '能力效果', 'Ability effects'],
}

export const itemTypeName = (type: string, locale: string): string => {
  const names = TYPE_NAMES[type]
  if (!names) return type
  return locale === 'en-US' ? names[2] : locale === 'zh-HK' ? names[1] : names[0]
}

/** 一种物品一次最多发放的数量（游戏服务端规则）。 */
export const GRANT_MAX = 99999999
const PAGE = 50

/** 「获取物品」表单的状态：在组件 setup 里调用，随组件销毁。types 为这个操作可以发放的种类。 */
export function useItemGrant(items: ItemNames, types: string[]) {
  /** 全部，按最大数量 */
  const all = ref(false)
  /** 选中的种类（空为全部种类）：全部时是要发放的种类，指定物品时只筛选列表 */
  const kinds = ref<string[]>([])
  const q = ref('')
  const list = ref<Item[]>([])
  const total = ref(0)
  const loading = ref(false)
  const error = ref<unknown>()
  const selected = ref<ItemNum[]>([])
  /** 新勾选的物品的数量 */
  const num = ref(1)
  let cursor = ''
  let seq = 0

  const load = async (more: boolean) => {
    const my = ++seq
    loading.value = true
    error.value = undefined
    try {
      const page = await items.page({
        q: q.value.trim(),
        types: kinds.value.length ? kinds.value : types,
        cursor: more ? cursor : '',
        limit: PAGE,
      })
      if (my !== seq) return
      list.value = more ? [...list.value, ...page.items] : page.items
      total.value = page.total
      cursor = page.nextCursor
    } catch (e) {
      if (my !== seq) return
      error.value = e
      if (!more) {
        list.value = []
        total.value = 0
      }
    } finally {
      if (my === seq) loading.value = false
    }
  }

  let timer: ReturnType<typeof setTimeout> | undefined
  const reload = (delay: number) => {
    clearTimeout(timer)
    timer = setTimeout(() => void load(false), delay)
  }
  watch(q, () => reload(250))
  watch([kinds, all], () => {
    if (!all.value) reload(0)
  })
  onScopeDispose(() => {
    clearTimeout(timer)
    seq++
  })
  void load(false)

  const clamp = (v: unknown) => Math.min(GRANT_MAX, Math.max(1, Math.floor(Number(v) || 1)))
  const toggleKind = (type: string) => {
    kinds.value = kinds.value.includes(type) ? kinds.value.filter((k) => k !== type) : [...kinds.value, type]
  }
  const picked = computed(() => new Set(selected.value.map((x) => x.id)))
  const remove = (id: number) => {
    selected.value = selected.value.filter((x) => x.id !== id)
  }
  const toggle = (id: number) => {
    if (picked.value.has(id)) remove(id)
    else selected.value = [...selected.value, { id, num: clamp(num.value) }]
  }
  /** 勾选列表里已经显示的全部物品 */
  const pickShown = () => {
    const add = list.value.filter((it) => !picked.value.has(it.id)).map((it) => ({ id: it.id, num: clamp(num.value) }))
    selected.value = [...selected.value, ...add]
  }
  const clear = () => {
    selected.value = []
  }
  const setNum = (id: number, v: unknown) => {
    selected.value = selected.value.map((x) => (x.id === id ? { id, num: clamp(v) } : x))
  }
  /** 把新勾选的数量用到已选的全部物品 */
  const applyNum = () => {
    selected.value = selected.value.map((x) => ({ id: x.id, num: clamp(num.value) }))
  }

  const hasMore = computed(() => list.value.length < total.value)
  /** 操作参数（服务端 pkg/mgp/overfield 的 ItemsParams）；指定物品时种类只用于筛选，不提交。 */
  const params = computed<Record<string, unknown>>(() =>
    all.value ? { types: kinds.value, all: true, items: [] } : { types: [], all: false, items: selected.value },
  )
  const empty = computed(() => !all.value && !selected.value.length)

  return {
    all,
    kinds,
    q,
    list,
    total,
    loading,
    error,
    selected,
    num,
    picked,
    hasMore,
    params,
    empty,
    loadMore: () => load(true),
    toggleKind,
    toggle,
    remove,
    pickShown,
    clear,
    setNum,
    applyNum,
  }
}
