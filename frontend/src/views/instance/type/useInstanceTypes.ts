import { deleteInstanceType, getInstanceTypes } from '@/api/instance'
import type { InstanceTypeInfo } from '@/types/v1/instance'

// 应用类型列表：类型页自己的数据，随页面销毁
export const useInstanceTypes = () => {
  const loading = ref(false)
  const instanceTypeList = ref<InstanceTypeInfo[]>([])

  const getInstanceTypeList = async () => {
    loading.value = true

    try {
      const { data: res } = await getInstanceTypes({})
      instanceTypeList.value = res?.types || []
    } finally {
      loading.value = false
    }
  }

  /** 删除类型；返回因此变为未分类的应用数 */
  const deleteTypeById = async (id: string) => {
    const { data } = await deleteInstanceType({ id })
    await getInstanceTypeList()
    return Number(data?.uncategorizedApps || 0)
  }

  return {
    loading,
    instanceTypeList,
    getInstanceTypeList,
    deleteTypeById,
  }
}
