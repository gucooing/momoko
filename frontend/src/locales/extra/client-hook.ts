// 客户端 Hook 在操作记录里的模块名与操作名（页面文案在 route/game/game-clients.ts）。
export default {
  'zh-CN': {
    system: { audit: { modules: { clientHook: '客户端 Hook' } } },
    systemV2: { audit: { types: { clientHookSave: '上传客户端 Hook 包', clientHookDelete: '删除客户端 Hook 包' } } },
  },
  'zh-HK': {
    system: { audit: { modules: { clientHook: '客戶端 Hook' } } },
    systemV2: { audit: { types: { clientHookSave: '上傳客戶端 Hook 包', clientHookDelete: '刪除客戶端 Hook 包' } } },
  },
  'en-US': {
    system: { audit: { modules: { clientHook: 'Client hooks' } } },
    systemV2: { audit: { types: { clientHookSave: 'Upload client hook package', clientHookDelete: 'Delete client hook package' } } },
  },
}
