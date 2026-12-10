// 赞助在操作记录里的模块名与操作名（页面文案在 route/pay/pay-sponsor.ts）。
export default {
  'zh-CN': {
    system: { audit: { modules: { sponsor: '赞助' } } },
    systemV2: {
      audit: {
        types: {
          sponsorChannelCreate: '添加赞助渠道',
          sponsorChannelUpdate: '编辑赞助渠道',
          sponsorChannelDelete: '删除赞助渠道',
          sponsorCostCreate: '添加赞助成本',
          sponsorCostUpdate: '编辑赞助成本',
          sponsorCostDelete: '删除赞助成本',
        },
      },
    },
  },
  'zh-HK': {
    system: { audit: { modules: { sponsor: '贊助' } } },
    systemV2: {
      audit: {
        types: {
          sponsorChannelCreate: '添加贊助渠道',
          sponsorChannelUpdate: '編輯贊助渠道',
          sponsorChannelDelete: '刪除贊助渠道',
          sponsorCostCreate: '添加贊助成本',
          sponsorCostUpdate: '編輯贊助成本',
          sponsorCostDelete: '刪除贊助成本',
        },
      },
    },
  },
  'en-US': {
    system: { audit: { modules: { sponsor: 'Sponsor' } } },
    systemV2: {
      audit: {
        types: {
          sponsorChannelCreate: 'Add sponsor link',
          sponsorChannelUpdate: 'Edit sponsor link',
          sponsorChannelDelete: 'Delete sponsor link',
          sponsorCostCreate: 'Add sponsor cost',
          sponsorCostUpdate: 'Edit sponsor cost',
          sponsorCostDelete: 'Delete sponsor cost',
        },
      },
    },
  },
}
