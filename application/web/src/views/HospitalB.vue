<template>
  <div class="emr-page">
    <div class="app-page-header">
      <a-page-header
        title="医院乙 · 跨院病历协同调阅终端"
        sub-title="Org3MSP · 链上仅存脱敏索引，调阅时依次执行只读预检、GCM 解密比对与原子复核记账"
        @back="() => $router.push('/')"
      >
        <template #extra>
          <div class="header-extra-wrap">
            <AccountBar role="HOSPITAL_B" @change="handleAccountChange" />
            <a-button @click="$router.push('/audit-logs')">
              <template #icon><AuditOutlined /></template>
              审计日志
            </a-button>
          </div>
        </template>
      </a-page-header>
    </div>

    <div class="app-content">
      <a-card :bordered="false">
        <template #title>
          <span>联盟链跨院脱敏病历索引目录（未调阅验权前不泄露患者姓名与诊断摘要）</span>
        </template>

        <template #extra>
          <div class="card-extra">
            <a-input-search
              v-model:value="keyword"
              placeholder="按病历编号 / 患者编码 / 科室检索"
              style="width: 245px"
              allow-clear
            />
            <a-radio-group v-model:value="authFilter" button-style="solid" @change="loadRecords">
              <a-radio-button value="">全部索引</a-radio-button>
              <a-radio-button value="GRANTED">有效授权</a-radio-button>
              <a-radio-button value="EXPIRED">已过期</a-radio-button>
              <a-radio-button value="UNGRANTED">未授权/失效</a-radio-button>
            </a-radio-group>
            <a-button @click="loadRecords" :loading="loading">
              <template #icon><ReloadOutlined /></template>
              刷新
            </a-button>
          </div>
        </template>

        <div class="table-container">
          <a-table
            :columns="columns"
            :data-source="filteredRecords"
            :loading="loading"
            :pagination="{ pageSize: 8, showTotal: (t: number) => `共检索到 ${t} 条链上脱敏病历索引` }"
            :scroll="{ x: 1380, y: 'calc(100vh - 340px)' }"
            row-key="id"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'id'">
                <div class="id-cell">
                  <a-tooltip :title="record.id">
                    <span class="id-text">{{ record.id }}</span>
                  </a-tooltip>
                  <CopyOutlined class="copy-icon" @click.stop="copyToClipboard(record.id)" />
                </div>
              </template>

              <template v-else-if="column.key === 'patient'">
                <span>{{ record.patientMasked || record.patientName }}</span>
                <span style="color: rgba(0,0,0,0.45); font-size: 12px;">（{{ record.patientCode || record.patientId }}）</span>
              </template>

              <template v-else-if="column.key === 'source'">
                {{ record.sourceHospital }} · {{ record.department }}
              </template>

              <template v-else-if="column.key === 'diagnosisTitle'">
                <a-tag color="default">
                  <LockOutlined />
                  <span style="margin-left: 4px;">{{ record.diagnosisTitle || '须患者授权后调阅解密' }}</span>
                </a-tag>
              </template>

              <template v-else-if="column.key === 'contentHash'">
                <div class="id-cell">
                  <a-tooltip :title="record.contentHash">
                    <span class="id-text">{{ record.contentHash }}</span>
                  </a-tooltip>
                  <CopyOutlined class="copy-icon" @click.stop="copyToClipboard(record.contentHash)" />
                </div>
              </template>

              <template v-else-if="column.key === 'authStatus'">
                <a-tag v-if="record.hospitalBAuthStatus === 'GRANTED'" color="green">
                  有效授权（至 {{ formatShortTime(record.hospitalBExpiresAt) }}）
                </a-tag>
                <a-tag v-else-if="record.hospitalBAuthStatus === 'EXPIRED'" color="orange">
                  授权已过期
                </a-tag>
                <a-tag v-else-if="record.hospitalBAuthStatus === 'REVOKED'" color="volcano">
                  患者已撤权
                </a-tag>
                <a-tag v-else color="default">
                  未获授权
                </a-tag>
              </template>

              <template v-else-if="column.key === 'updateTime'">
                <span>{{ formatTime(record.updateTime) }}</span>
              </template>

              <template v-else-if="column.key === 'action'">
                <a-button
                  type="primary"
                  size="small"
                  :ghost="record.hospitalBAuthStatus !== 'GRANTED'"
                  :loading="accessingId === record.id"
                  @click="handleAccessRecord(record)"
                >
                  <template #icon><FileSearchOutlined /></template>
                  调阅病历正文
                </a-button>
              </template>
            </template>
          </a-table>
        </div>
      </a-card>
    </div>

    <!-- 1. 正常授权且哈希一致：展示完整解密病历详情 -->
    <RecordDetailModal
      :visible="showDetailModal"
      :detail="activeDetail"
      modal-title="医院乙跨院调阅电子病历（链上有效授权 + AES-256-GCM 与 SHA-256 核验通过）"
      @close="showDetailModal = false"
    />

    <!-- 2. 未授权、已撤权或已过期：展示链上授权拦截弹窗 -->
    <AccessDeniedModal
      :visible="showDeniedModal"
      :payload="deniedPayload"
      @close="showDeniedModal = false"
    />

    <!-- 3. 链下 SQLite 数据被改动导致 GCM 认证或哈希不匹配：弹出高危数据篡改告警弹窗 -->
    <TamperAlertModal
      :visible="showTamperModal"
      :payload="tamperPayload"
      @close="showTamperModal = false"
    />

    <BlockDrawer org-label="医院乙 Org3MSP" :fetcher="hospitalBApi.getBlockList" />
  </div>
</template>

<script setup lang="ts">
import { ref, computed } from 'vue';
import { message } from 'ant-design-vue';
import {
  ReloadOutlined,
  CopyOutlined,
  FileSearchOutlined,
  AuditOutlined,
  LockOutlined,
} from '@ant-design/icons-vue';
import { hospitalBApi } from '../api';
import type {
  AccessDeniedPayload,
  DataTamperedPayload,
  MedicalRecordMeta,
  UserAccount,
  VerifiedRecordDetail,
} from '../types';
import { copyToClipboard, fetchAllRecordPages } from '../utils';
import AccountBar from '../components/AccountBar.vue';
import BlockDrawer from '../components/BlockDrawer.vue';
import RecordDetailModal from '../components/RecordDetailModal.vue';
import AccessDeniedModal from '../components/AccessDeniedModal.vue';
import TamperAlertModal from '../components/TamperAlertModal.vue';

const currentDoctor = ref<UserAccount | null>(null);
const records = ref<MedicalRecordMeta[]>([]);
const loading = ref(false);
const authFilter = ref('');
const keyword = ref('');
const accessingId = ref('');

const showDetailModal = ref(false);
const activeDetail = ref<VerifiedRecordDetail | null>(null);

const showDeniedModal = ref(false);
const deniedPayload = ref<AccessDeniedPayload | null>(null);

const showTamperModal = ref(false);
const tamperPayload = ref<DataTamperedPayload | null>(null);

const columns = [
  { title: '病历编号', dataIndex: 'id', key: 'id', width: 195 },
  { title: '患者（脱敏）', key: 'patient', width: 165 },
  { title: '来源医院 / 科室', key: 'source', width: 160 },
  { title: '敏感诊断摘要（隐私隔离）', key: 'diagnosisTitle', width: 220 },
  { title: '链上载荷 SHA-256 哈希', dataIndex: 'contentHash', key: 'contentHash', width: 205 },
  { title: '当前本院授权状态', key: 'authStatus', width: 205 },
  { title: '更新时间', dataIndex: 'updateTime', key: 'updateTime', width: 165 },
  { title: '跨院调阅操作', key: 'action', width: 145, fixed: 'right' as const },
];

const filteredRecords = computed(() => {
  const kw = keyword.value.trim().toLowerCase();
  if (!kw) return records.value;
  return records.value.filter(
    (r) =>
      r.id.toLowerCase().includes(kw) ||
      (r.patientMasked || '').toLowerCase().includes(kw) ||
      (r.patientCode || r.patientId).toLowerCase().includes(kw) ||
      r.department.toLowerCase().includes(kw)
  );
});

const formatTime = (t?: string) => (t ? new Date(t).toLocaleString() : '-');
const formatShortTime = (t?: string) => {
  if (!t) return '-';
  const d = new Date(t);
  return `${String(d.getMonth() + 1).padStart(2, '0')}/${String(d.getDate()).padStart(2, '0')} ${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
};

const loadRecords = async () => {
  loading.value = true;
  try {
    const res = await fetchAllRecordPages(
      hospitalBApi.listRecords,
      { authFilter: authFilter.value },
      50
    );
    records.value = res.records;
  } catch (err: any) {
    message.error(err.message || '加载链上病历索引失败');
  } finally {
    loading.value = false;
  }
};

const handleAccountChange = (user: UserAccount) => {
  currentDoctor.value = user;
  loadRecords();
};

const handleAccessRecord = async (rec: MedicalRecordMeta) => {
  accessingId.value = rec.id;
  try {
    const detail = await hospitalBApi.accessRecord(rec.id);
    activeDetail.value = detail;
    showDetailModal.value = true;
  } catch (err: any) {
    if (err.code === 403) {
      deniedPayload.value = (err.data as AccessDeniedPayload) || {
        recordId: rec.id,
        authStatus: rec.hospitalBAuthStatus || 'REVOKED',
        reason: err.message || '无有效访问授权',
      };
      showDeniedModal.value = true;
      await loadRecords();
    } else if (err.code === 4091 && err.data) {
      tamperPayload.value = err.data as DataTamperedPayload;
      showTamperModal.value = true;
    } else {
      message.error(err.message || '调阅请求失败');
    }
  } finally {
    accessingId.value = '';
  }
};
</script>
