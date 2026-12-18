<template>
  <a-modal
    :visible="visible"
    :width="660"
    @cancel="$emit('close')"
  >
    <template #title>
      <div class="denied-title">
        <StopFilled class="denied-icon" />
        <span>跨院调阅被拦截 — 区块链授权核验未通过</span>
      </div>
    </template>

    <div v-if="payload">
      <a-alert
        type="warning"
        show-icon
        :message="payload.authStatus === 'REVOKED' ? '患者已撤销访问授权，链码已拒绝本次调阅请求' : '患者尚未授予访问授权，链码已拒绝本次调阅请求'"
        :description="payload.reason"
        style="margin-bottom: 16px;"
      />

      <a-descriptions bordered size="small" :column="1">
        <a-descriptions-item label="目标病历编号">
          <span class="mono">{{ payload.recordId }}</span>
        </a-descriptions-item>
        <a-descriptions-item label="链上授权状态">
          <a-tag v-if="payload.authStatus === 'REVOKED'" color="volcano">REVOKED（授权已被患者撤销）</a-tag>
          <a-tag v-else color="default">NONE（未获患者授权）</a-tag>
        </a-descriptions-item>
        <a-descriptions-item label="安全处置结果">
          后端已直接阻断链下 SQLite 读取与解密流程，未泄露任何病历正文内容
        </a-descriptions-item>
        <a-descriptions-item v-if="payload.auditTxId" label="链上拦截审计 TxID">
          <span class="mono">{{ payload.auditTxId }}</span>
        </a-descriptions-item>
      </a-descriptions>
    </div>

    <template #footer>
      <a-button @click="$router.push('/audit-logs')">查看链上拦截审计记录</a-button>
      <a-button type="primary" @click="$emit('close')">关闭</a-button>
    </template>
  </a-modal>
</template>

<script setup lang="ts">
import { StopFilled } from '@ant-design/icons-vue';
import type { AccessDeniedPayload } from '../types';

defineProps<{
  visible: boolean;
  payload: AccessDeniedPayload | null;
}>();

defineEmits<{
  (e: 'close'): void;
}>();
</script>

<style scoped>
.denied-title {
  display: flex;
  align-items: center;
  gap: 8px;
  color: #d46b08;
  font-weight: 600;
}

.denied-icon {
  color: #fa8c16;
  font-size: 18px;
}

.mono {
  font-family: 'SFMono-Regular', Consolas, Menlo, monospace;
  word-break: break-all;
}
</style>
