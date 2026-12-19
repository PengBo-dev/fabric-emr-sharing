<template>
  <a-modal
    :visible="visible"
    :width="820"
    :title="modalTitle"
    @cancel="$emit('close')"
  >
    <div v-if="detail">
      <a-alert
        type="success"
        show-icon
        message="区块链授权核验与链下加密完整性比对通过"
        :description="`加密存储算法：${detail.cipherAlgo}（SQLite 密文认证解密成功，重算完整病历载荷 SHA-256 与链上存证哈希 100% 一致，数据真实可信）`"
        style="margin-bottom: 16px;"
      />

      <a-descriptions bordered size="small" :column="2" style="margin-bottom: 16px;">
        <a-descriptions-item label="病历编号">
          <span class="mono">{{ detail.record.id }}</span>
        </a-descriptions-item>
        <a-descriptions-item label="患者信息">
          {{ detail.record.patientName }}（{{ detail.record.patientId }}）
        </a-descriptions-item>
        <a-descriptions-item label="来源医院 / 科室">
          {{ detail.record.sourceHospital }} · {{ detail.record.department }}
        </a-descriptions-item>
        <a-descriptions-item label="主诊医生">
          {{ detail.record.doctorName }}（{{ detail.record.doctorId }}）
        </a-descriptions-item>
        <a-descriptions-item label="诊断摘要（链下解密）" :span="2">
          <strong>{{ detail.record.diagnosisTitle }}</strong>
        </a-descriptions-item>
        <a-descriptions-item label="链上存证哈希" :span="2">
          <span class="mono hash-ok">{{ detail.onChainHash }}</span>
          <a-tag color="green" style="margin-left: 8px;">链上基准</a-tag>
        </a-descriptions-item>
        <a-descriptions-item label="解密重算哈希" :span="2">
          <span class="mono hash-ok">{{ detail.calculatedHash }}</span>
          <a-tag color="success" style="margin-left: 8px;">校验一致 ✓</a-tag>
        </a-descriptions-item>
        <a-descriptions-item v-if="detail.accessTxId" label="本次调阅审计 TxID" :span="2">
          <span class="mono">{{ detail.accessTxId }}</span>
        </a-descriptions-item>
      </a-descriptions>

      <div class="content-box">
        <div class="content-box-header">完整电子病历正文（链下 SQLite AES-256-GCM 解密还原）</div>
        <pre class="content-pre">{{ detail.content }}</pre>
      </div>
    </div>

    <template #footer>
      <a-button type="primary" @click="$emit('close')">关闭</a-button>
    </template>
  </a-modal>
</template>

<script setup lang="ts">
import type { VerifiedRecordDetail } from '../types';

defineProps<{
  visible: boolean;
  detail: VerifiedRecordDetail | null;
  modalTitle?: string;
}>();

defineEmits<{
  (e: 'close'): void;
}>();
</script>

<style scoped>
.mono {
  font-family: 'SFMono-Regular', Consolas, Menlo, monospace;
  font-size: 12.5px;
  word-break: break-all;
}

.hash-ok {
  color: #237804;
}

.content-box {
  border: 1px solid #d9d9d9;
  border-radius: 6px;
  overflow: hidden;
}

.content-box-header {
  background: #f6ffed;
  border-bottom: 1px solid #b7eb8f;
  padding: 8px 14px;
  font-weight: 600;
  color: #135200;
  font-size: 13.5px;
}

.content-pre {
  margin: 0;
  padding: 14px;
  background: #fafafa;
  white-space: pre-wrap;
  word-wrap: break-word;
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', 'PingFang SC', 'Microsoft YaHei', sans-serif;
  font-size: 14px;
  line-height: 1.75;
  color: #262626;
  max-height: 280px;
  overflow-y: auto;
}
</style>
