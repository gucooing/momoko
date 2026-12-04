export default {
  'zh-CN': {
    system: { audit: { modules: { pay: '支付', gameServer: '游戏服务器' } } },
    systemV2: {
      audit: {
        types: {
          payWalletAdjust: '调整钱包余额',
          payOrderRefund: '支付订单退款',
          payOrderClose: '关闭支付订单',
          payOrderNotify: '重新通知商户',
          payOrderNotifyUndelivered: '重新通知全部未送达的订单',
          payOrderMarkPaid: '标记支付订单为已支付',
          payMerchantCreate: '新建支付商户',
          payMerchantUpdate: '编辑支付商户',
          payMerchantKeyReset: '更换商户密钥',
          gameServerPayConnect: '游戏服务器接入支付',
        },
      },
    },
  },
  'zh-HK': {
    system: { audit: { modules: { pay: '支付', gameServer: '遊戲伺服器' } } },
    systemV2: {
      audit: {
        types: {
          payWalletAdjust: '調整錢包餘額',
          payOrderRefund: '支付訂單退款',
          payOrderClose: '關閉支付訂單',
          payOrderNotify: '重新通知商戶',
          payOrderNotifyUndelivered: '重新通知全部未送達的訂單',
          payOrderMarkPaid: '標記支付訂單為已支付',
          payMerchantCreate: '新增支付商戶',
          payMerchantUpdate: '編輯支付商戶',
          payMerchantKeyReset: '更換商戶密鑰',
          gameServerPayConnect: '遊戲伺服器接入支付',
        },
      },
    },
  },
  'en-US': {
    system: { audit: { modules: { pay: 'Payments', gameServer: 'Game servers' } } },
    systemV2: {
      audit: {
        types: {
          payWalletAdjust: 'Adjust wallet balance',
          payOrderRefund: 'Refund payment order',
          payOrderClose: 'Close payment order',
          payOrderNotify: 'Notify merchant again',
          payOrderNotifyUndelivered: 'Notify all undelivered orders again',
          payOrderMarkPaid: 'Mark payment order paid',
          payMerchantCreate: 'Create payment merchant',
          payMerchantUpdate: 'Edit payment merchant',
          payMerchantKeyReset: 'Replace merchant keys',
          gameServerPayConnect: 'Connect game server to payments',
        },
      },
    },
  },
}
