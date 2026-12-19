<template>
  <div class="emr-page">
    <div class="app-page-header">
      <a-page-header
        title="联盟链全流程操作审计日志"
        sub-title="Hyperledger Fabric 不可篡改审计追踪 · 登记、限时授权、撤权、调阅、越权/过期拦截与篡改告警"
        @back="() => $router.push('/')"
      >
        <template #extra>
          <div class="header-extra-wrap">
            <AccountBar :role="auditRole" @change="handleAccountChange" />
            <a-button @click="$router.push('/hospital-a')">医院甲端</a-button>
            <a-button @click="$router.push('/patient')">患者端</a-button>
            <a-button @click="$router.push('/hospital-b')">医院乙端</a-button>
          </div>
        </template>
      </a-page-header>
    </div>

    <div class="app-content">
      <a-card :bordered="false">
        <template #title>
          <span>链上审计记录列表</span>
          <a-tag v-if="auditRole === 'PATIENT'" color="green" style="margin-left: 10px;">
            已按患者身份隔离 · 仅展示本人病历相关记录
          </a-tag>
        </template>

        <template #extra>
          <div class="card-extra">
            <a-input-search
              v-model:value="recordIdFilter"
              placeholder="按病历编号检索审计轨迹"
              style="width: 220px"
              allow-clear
              @search="loadLogs"
            />
            <a-radio-group v-model:value="actionFilter" button-style="solid" @change="loadLogs">
              <a-radio-button value="">全部</a-radio-button>
              <a-radio-button value="REGISTER_RECORD">病历登记</a-radio-button>
              <a-radio-button value="GRANT_ACCESS">患者授权</a-radio-button>
              <a-radio-button value="REVOKE_ACCESS">撤销授权</a-radio-button>
              <a-radio-button value="ACCESS_VIEW">跨院调阅</a-radio-button>
              <a-radio-button value="ACCESS_DENIED">越权/过期拦截</a-radio-button>
              <a-radio-button value="TAMPER_DETECTED">篡改告警</a-radio-button>
            </a-radio-group>
            <a-button @click="loadLogs" :loading="loading">
              <template #icon><ReloadOutlined /></template>
              刷新
            </a-button>
          </div>
        </template>

        <div class="table-container">
          <a-table
            :columns="columns"
            :data-source="logs"
            :loading="loading"
            :pagination="{ pageSize: 10, showTotal: (t: number) => `共 ${t} 条链上审计记录` }"
            :scroll="{ x: 1440, y: 'calc(100vh - 340px)' }"
            row-key="txId"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'timestamp'">
                <span>{{ formatTime(record.timestamp) }}</span>
              </template>

              <template v-else-if="column.key === 'action'">
                <a-tag :color="actionMeta(record.action).color">
                  {{ actionMeta(record.action).label }}
                </a-tag>
              </template>

              <template v-else-if="column.key === 'result'">
                <a-tag v-if="record.result === 'SUCCESS'" color="success">通过</a-tag>
                <a-tag v-else-if="record.result === 'DENIED'" color="warning">已拦截</a-tag>
                <a-tag v-else color="error">安全告警</a-tag>
              </template>

              <template v-else-if="column.key === 'recordId'">
                <div class="id-cell">
                  <span class="id-text">{{ record.recordId }}</span>
                  <CopyOutlined class="copy-icon" @click.stop="copyToClipboard(record.recordId)" />
                </div>
              </template>

              <template v-else-if="column.key === 'operator'">
                <span>{{ record.operatorRole }}（{{ record.operatorOrg }}）· {{ record.operatorName }}</span>
              </template>

              <template v-else-if="column.key === 'detail'">
                <a-tooltip :title="normalizeUtcInText(record.detail)">
                  <span class="detail-ellipsis">{{ normalizeUtcInText(record.detail) }}</span>
                </a-tooltip>
              </template>

              <template v-else-if="column.key === 'txId'">
                <div class="id-cell">
                  <a-tooltip :title="record.txId">
                    <span class="id-text">{{ record.txId }}</span>
                  </a-tooltip>
                  <CopyOutlined class="copy-icon" @click.stop="copyToClipboard(record.txId)" />
                </div>
              </template>
            </template>
          </a-table>
        </div>
      </a-card>
    </div>

    <BlockDrawer org-label="联盟链全局账本" :fetcher="auditApi.getBlockList" />
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue';
import { message } from 'ant-design-vue';
import { ReloadOutlined, CopyOutlined } from '@ant-design/icons-vue';
import { auditApi } from '../api';
import type { AuditLogItem, UserAccount } from '../types';
import { copyToClipboard, normalizeUtcInText } from '../utils';
import AccountBar from '../components/AccountBar.vue';
import BlockDrawer from '../components/BlockDrawer.vue';

const savedRole = sessionStorage.getItem('emr_active_role');
const auditRole = ref<'HOSPITAL_A' | 'PATIENT' | 'HOSPITAL_B'>(
  savedRole === 'PATIENT' || savedRole === 'HOSPITAL_B' ? savedRole : 'HOSPITAL_A'
);

const logs = ref<AuditLogItem[]>([]);
const loading = ref(false);
const recordIdFilter = ref('');
const actionFilter = ref('');

const columns = [
  { title: '链上时间戳', dataIndex: 'timestamp', key: 'timestamp', width: 165 },
  { title: '操作类型', dataIndex: 'action', key: 'action', width: 115 },
  { title: '结果', dataIndex: 'result', key: 'result', width: 85 },
  { title: '关联病历编号', dataIndex: 'recordId', key: 'recordId', width: 185 },
  { title: '操作机构与人员', key: 'operator', width: 225 },
  { title: '链上审计详情（脱敏）', dataIndex: 'detail', key: 'detail', width: 470 },
  { title: '区块链交易哈希 (TxID)', dataIndex: 'txId', key: 'txId', width: 180 },
];

const actionMeta = (action: string) => {
  switch (action) {
    case 'REGISTER_RECORD':
      return { label: '病历登记', color: 'blue' };
    case 'GRANT_ACCESS':
      return { label: '患者授权', color: 'green' };
    case 'REVOKE_ACCESS':
      return { label: '撤销授权', color: 'orange' };
    case 'ACCESS_VIEW':
      return { label: '跨院调阅', color: 'purple' };
    case 'ACCESS_DENIED':
      return { label: '越权拦截', color: 'volcano' };
    case 'TAMPER_DETECTED':
      return { label: '篡改告警', color: 'red' };
    default:
      return { label: action, color: 'default' };
  }
};

const formatTime = (t: string) => (t ? new Date(t).toLocaleString() : '-');

const loadLogs = async () => {
  loading.value = true;
  try {
    logs.value = await auditApi.listLogs({
      recordId: recordIdFilter.value.trim(),
      action: actionFilter.value,
    });
  } catch (err: any) {
    message.error(err.message || '加载审计日志失败');
  } finally {
    loading.value = false;
  }
};

const handleAccountChange = (_user: UserAccount) => {
  loadLogs();
};
</script>

<style scoped>
.detail-ellipsis {
  display: inline-block;
  max-width: 450px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  vertical-align: middle;
}
</style>
