<!-- 学マス 操作的参数表单（GmGame.paramsForm）：按操作定义里的 JSON Schema 渲染（GmSchemaForm）；没有参数的操作不显示。 -->
<template>
  <GmSchemaForm
    v-if="hasParams"
    :model-value="modelValue"
    :schema="operation.params"
    :pid="targets.length === 1 ? targets[0]?.pid : undefined"
    :locked="locked"
    :disabled="disabled"
    @update:model-value="(v: Record<string, unknown>) => emit('update:modelValue', v)"
  />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { OperationDef } from '@/games/mgp'
import type { GmTargetRef } from '../../operations/types'
import GmSchemaForm from './GmSchemaForm.vue'

const props = defineProps<{ operation: OperationDef; modelValue: Record<string, unknown>; targets: GmTargetRef[]; locked: string[]; disabled: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: Record<string, unknown>]; 'update:invalid': [reason: string] }>()

const hasParams = computed(() => Object.keys(props.operation.params?.properties || {}).length > 0)
</script>
