<template>
  <div class="emr-page">
    <div class="app-page-header">
      <a-page-header
        title="联盟链全流程操作审计日志"
        sub-title="Hyperledger Fabric 链上不可篡改审计追踪 · 覆盖病历登记、授权、撤权、调阅、越权拦截与篡改告警"
        @back="() => $router.push('/')"
      >
        <template #extra>
          <div class="header-extra-wrap">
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
        </template>

        <template #extra>
          <div class="card-extra">
            <a-input-search
              v-model:value="recordIdFilter"
              placeholder="按病历编号检索审计轨迹"
              style="width: 240px"
              allow-clear
              @search="loadLogs"
            />
            <a-radio-group v-model:value="actionFilter" button-style="solid" @change="loadLogs">
              <a-radio-button value="">全部</a-radio-button>
              <a-radio-button value="REGISTER_RECORD">病历登记</a-radio-button>
              <a-radio-button value="GRANT_ACCESS">患者授权</a-radio-button>
              <a-radio-button value="REVOKE_ACCESS">撤销授权</a-radio-button>
              <a-radio-button value="ACCESS_VIEW">跨院调阅</a-radio-button>
              <a-radio-button value="ACCESS_DENIED">越权拦截</a-radio-button>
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
            :scroll="{ x: 1380, y: 'calc(100vh - 340px)' }"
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
import { ref, onMounted } from 'vue';
import { message } from 'ant-design-vue';
import { ReloadOutlined, CopyOutlined } from '@ant-design/icons-vue';
import { auditApi } from '../api';
import type { AuditLogItem } from '../types';
import { copyToClipboard } from '../utils';
import BlockDrawer from '../components/BlockDrawer.vue';

const logs = ref<AuditLogItem[]>([]);
const loading = ref(false);
const recordIdFilter = ref('');
const actionFilter = ref('');

const columns = [
  { title: '链上时间戳', dataIndex: 'timestamp', key: 'timestamp', width: 175 },
  { title: '操作类型', dataIndex: 'action', key: 'action', width: 120 },
  { title: '结果', dataIndex: 'result', key: 'result', width: 95 },
  { title: '关联病历编号', dataIndex: 'recordId', key: 'recordId', width: 190 },
  { title: '操作机构与人员', key: 'operator', width: 250 },
  { title: '链上审计详情', dataIndex: 'detail', key: 'detail', width: 380, ellipsis: { showTitle: true } },
  { title: '区块链交易哈希 (TxID)', dataIndex: 'txId', key: 'txId', width: 200 },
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

onMounted(() => {
  loadLogs();
});
</script>
