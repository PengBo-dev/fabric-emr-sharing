<template>
  <a-modal
    :visible="visible"
    :width="680"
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
        :message="alertTitle"
        :description="normalizedReason"
        style="margin-bottom: 16px;"
      />

      <a-descriptions bordered size="small" :column="1">
        <a-descriptions-item label="目标病历编号">
          <span class="mono">{{ payload.recordId }}</span>
        </a-descriptions-item>
        <a-descriptions-item label="链上授权状态">
          <a-tag v-if="payload.authStatus === 'REVOKED'" color="volcano">REVOKED（授权已被患者撤销）</a-tag>
          <a-tag v-else-if="payload.authStatus === 'EXPIRED'" color="orange">EXPIRED（授权有效期已届满）</a-tag>
          <a-tag v-else color="default">NONE（未获患者授权）</a-tag>
        </a-descriptions-item>
        <a-descriptions-item v-if="payload.expiresAt" label="授权到期时间">
          <span>{{ formatDateTimeCN(payload.expiresAt) }}</span>
        </a-descriptions-item>
        <a-descriptions-item label="安全处置结果">
          后端已直接阻断链下 SQLite 读取与解密流程，未泄露任何患者姓名、诊断摘要或病历正文
        </a-descriptions-item>
        <a-descriptions-item v-if="payload.auditTxId" label="链上拦截审计 TxID">
          <span class="mono">{{ payload.auditTxId }}</span>
          <a-tag v-if="payload.deduplicated" color="blue" style="margin-left: 8px;">60 秒内已复用既有拦截记录</a-tag>
        </a-descriptions-item>
      </a-descriptions>
    </div>

    <template #footer>
      <a-button @click="goAudit">查看链上拦截审计记录</a-button>
      <a-button type="primary" @click="$emit('close')">关闭</a-button>
    </template>
  </a-modal>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { useRouter } from 'vue-router';
import { StopFilled } from '@ant-design/icons-vue';
import type { AccessDeniedPayload } from '../types';
import { formatDateTimeCN, normalizeUtcInText } from '../utils';

const router = useRouter();

const props = defineProps<{
  visible: boolean;
  payload: AccessDeniedPayload | null;
}>();

const emit = defineEmits<{
  (e: 'close'): void;
}>();

const normalizedReason = computed(() => normalizeUtcInText(props.payload?.reason));

const alertTitle = computed(() => {
  if (props.payload?.authStatus === 'REVOKED') {
    return '患者已撤销访问授权，链码已拒绝本次调阅请求';
  }
  if (props.payload?.authStatus === 'EXPIRED') {
    return '患者授予的临时访问权限已过期，链码已自动拒绝本次调阅请求';
  }
  return '患者尚未授予访问授权，链码已拒绝本次调阅请求';
});

const goAudit = () => {
  emit('close');
  router.push('/audit-logs');
};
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
