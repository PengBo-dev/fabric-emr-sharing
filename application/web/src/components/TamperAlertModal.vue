<template>
  <a-modal
    :visible="visible"
    :width="780"
    :maskClosable="false"
    @cancel="$emit('close')"
  >
    <template #title>
      <div class="tamper-modal-title">
        <WarningFilled class="tamper-icon" />
        <span>高危安全告警：检测到电子病历数据被篡改！</span>
      </div>
    </template>

    <div v-if="payload" class="tamper-body">
      <a-alert
        type="error"
        show-icon
        message="链上/链下数据完整性校验失败（AES-256-GCM 认证或 SHA-256 哈希不一致）"
        :description="payload.reason || '系统检测到本地 SQLite 加密病历完整性被破坏，已自动阻断正文展示并将篡改告警写入链上审计日志。'"
        style="margin-bottom: 16px;"
      />

      <a-descriptions bordered size="small" :column="2" style="margin-bottom: 16px;">
        <a-descriptions-item label="异常病历编号" :span="2">
          <span class="mono-text">{{ payload.recordId }}</span>
        </a-descriptions-item>
        <a-descriptions-item label="所属患者（脱敏）">
          {{ payload.patientName || '-' }}
        </a-descriptions-item>
        <a-descriptions-item label="来源机构">
          {{ payload.sourceHospital || '医院甲' }}
        </a-descriptions-item>
        <a-descriptions-item label="安全处置" :span="2">
          {{ payload.diagnosisTitle || '已阻断展示，且未记入有效调阅日志' }}
        </a-descriptions-item>
        <a-descriptions-item v-if="payload.auditTxId" label="链上告警存证 TxID" :span="2">
          <span class="mono-text">{{ payload.auditTxId }}</span>
          <a-tag v-if="payload.alertDeduplicated" color="green" style="margin-left: 8px;">已复用既有告警存证（未重复写区块）</a-tag>
        </a-descriptions-item>
        <a-descriptions-item v-else-if="payload.alertPersistError" label="链上告警状态" :span="2">
          <a-tag color="warning">链上告警暂未写入：{{ payload.alertPersistError }}</a-tag>
        </a-descriptions-item>
      </a-descriptions>

      <div class="hash-compare-box">
        <div class="hash-row expected">
          <div class="hash-header">
            <span class="hash-title">区块链存证原始哈希（明文载荷 SHA-256）</span>
            <a-tag color="green">链上不可篡改基准</a-tag>
          </div>
          <div class="hash-code">{{ payload.expectedHash }}</div>
        </div>

        <div class="hash-divider">
          {{
            payload.corruptedRaw
              ? '⚡ 校验结果：AES-256-GCM 认证解密失败，无法还原原文（已留存损坏密文摘要）'
              : '⚡ 完整性校验结果：解密明文哈希不匹配（Tampered）'
          }}
        </div>

        <div class="hash-row actual">
          <div class="hash-header">
            <span class="hash-title">
              {{
                payload.corruptedRaw
                  ? '损坏密文留证摘要（SHA-256，GCM 解密已先失败）'
                  : '解密明文重算哈希（SHA-256）'
              }}
            </span>
            <a-tag color="red">
              {{ payload.corruptedRaw ? '密文认证标签损坏' : '明文哈希不匹配' }}
            </a-tag>
          </div>
          <div class="hash-code mismatch">{{ payload.actualHash }}</div>
        </div>
      </div>
    </div>

    <template #footer>
      <a-button @click="goAudit">查看链上审计日志</a-button>
      <a-button type="primary" danger @click="$emit('close')">确认并关闭告警</a-button>
    </template>
  </a-modal>
</template>

<script setup lang="ts">
import { useRouter } from 'vue-router';
import { WarningFilled } from '@ant-design/icons-vue';
import type { DataTamperedPayload } from '../types';

const router = useRouter();

defineProps<{
  visible: boolean;
  payload: DataTamperedPayload | null;
}>();

const emit = defineEmits<{
  (e: 'close'): void;
}>();

const goAudit = () => {
  emit('close');
  router.push('/audit-logs');
};
</script>

<style scoped>
.tamper-modal-title {
  display: flex;
  align-items: center;
  gap: 8px;
  color: #cf1322;
  font-size: 17px;
  font-weight: 600;
}

.tamper-icon {
  font-size: 20px;
  color: #ff4d4f;
}

.mono-text {
  font-family: 'SFMono-Regular', Consolas, Menlo, monospace;
  font-weight: 600;
  word-break: break-all;
}

.hash-compare-box {
  border: 1px solid #ffa39e;
  background: #fff2f0;
  border-radius: 8px;
  padding: 14px 16px;
}

.hash-row {
  background: #ffffff;
  border-radius: 6px;
  padding: 10px 12px;
  border: 1px solid #f0f0f0;
}

.hash-row.expected {
  border-left: 4px solid #52c41a;
}

.hash-row.actual {
  border-left: 4px solid #ff4d4f;
}

.hash-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 6px;
}

.hash-title {
  font-size: 13px;
  font-weight: 600;
  color: rgba(0, 0, 0, 0.85);
}

.hash-code {
  font-family: 'SFMono-Regular', Consolas, Menlo, monospace;
  font-size: 13px;
  word-break: break-all;
  background: #fafafa;
  padding: 6px 8px;
  border-radius: 4px;
  color: #262626;
}

.hash-code.mismatch {
  background: #fff1f0;
  color: #cf1322;
  font-weight: 600;
}

.hash-divider {
  text-align: center;
  color: #cf1322;
  font-weight: 600;
  font-size: 13px;
  padding: 8px 0;
}
</style>
