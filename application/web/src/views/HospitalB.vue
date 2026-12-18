<template>
  <div class="emr-page">
    <div class="app-page-header">
      <a-page-header
        title="医院乙 · 跨院病历协同调阅终端"
        sub-title="联盟链组织 Org3MSP · 调阅前强制核验链上有效授权，解密后重算 SHA-256 比对防篡改"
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
          <span>联盟链跨院病历共享索引目录（仅展示脱敏元数据，正文须经链上验权调阅）</span>
        </template>

        <template #extra>
          <div class="card-extra">
            <a-input-search
              v-model:value="keyword"
              placeholder="按病历编号 / 患者姓名检索"
              style="width: 260px"
              allow-clear
            />
            <a-radio-group v-model:value="authFilter" button-style="solid" @change="loadRecords">
              <a-radio-button value="">全部索引</a-radio-button>
              <a-radio-button value="GRANTED">已获授权</a-radio-button>
              <a-radio-button value="UNGRANTED">未授权 / 已撤权</a-radio-button>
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
            :pagination="{ pageSize: 8, showTotal: (t: number) => `共检索到 ${t} 条链上病历索引` }"
            :scroll="{ x: 1320, y: 'calc(100vh - 340px)' }"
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
                <span>{{ record.patientName }}</span>
                <span style="color: rgba(0,0,0,0.45); font-size: 12px;">（{{ record.patientId }}）</span>
              </template>

              <template v-else-if="column.key === 'source'">
                {{ record.sourceHospital }} · {{ record.department }}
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
                <a-tag v-if="isHospitalBGranted(record)" color="green">
                  患者已授权本院
                </a-tag>
                <a-tag v-else color="volcano">
                  未授权 / 已撤权
                </a-tag>
              </template>

              <template v-else-if="column.key === 'updateTime'">
                <span>{{ formatTime(record.updateTime) }}</span>
              </template>

              <template v-else-if="column.key === 'action'">
                <a-button
                  type="primary"
                  size="small"
                  :ghost="!isHospitalBGranted(record)"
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
      modal-title="医院乙跨院调阅电子病历（链上有效授权 + SHA-256 哈希核验通过）"
      @close="showDetailModal = false"
    />

    <!-- 2. 未授权或已被患者撤销授权：展示链上授权拦截弹窗 -->
    <AccessDeniedModal
      :visible="showDeniedModal"
      :payload="deniedPayload"
      @close="showDeniedModal = false"
    />

    <!-- 3. 链下 SQLite 数据被改动导致哈希不匹配：弹出高危数据篡改告警弹窗 -->
    <TamperAlertModal
      :visible="showTamperModal"
      :payload="tamperPayload"
      @close="showTamperModal = false"
    />

    <BlockDrawer org-label="医院乙 Org3MSP" :fetcher="hospitalBApi.getBlockList" />
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue';
import { message } from 'ant-design-vue';
import {
  ReloadOutlined,
  CopyOutlined,
  FileSearchOutlined,
  AuditOutlined,
} from '@ant-design/icons-vue';
import { hospitalBApi } from '../api';
import type {
  AccessDeniedPayload,
  DataTamperedPayload,
  MedicalRecordMeta,
  UserAccount,
  VerifiedRecordDetail,
} from '../types';
import { copyToClipboard } from '../utils';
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
  { title: '病历编号', dataIndex: 'id', key: 'id', width: 190 },
  { title: '患者', key: 'patient', width: 165 },
  { title: '来源医院 / 科室', key: 'source', width: 165 },
  { title: '诊断摘要（链上索引）', dataIndex: 'diagnosisTitle', key: 'diagnosisTitle', width: 240, ellipsis: true },
  { title: '链上原文 SHA-256 哈希', dataIndex: 'contentHash', key: 'contentHash', width: 220 },
  { title: '当前本院授权状态', key: 'authStatus', width: 150 },
  { title: '更新时间', dataIndex: 'updateTime', key: 'updateTime', width: 170 },
  { title: '跨院调阅操作', key: 'action', width: 150, fixed: 'right' as const },
];

const filteredRecords = computed(() => {
  const kw = keyword.value.trim().toLowerCase();
  if (!kw) return records.value;
  return records.value.filter(
    (r) =>
      r.id.toLowerCase().includes(kw) ||
      r.patientName.toLowerCase().includes(kw) ||
      r.patientId.toLowerCase().includes(kw) ||
      r.diagnosisTitle.toLowerCase().includes(kw)
  );
});

const isHospitalBGranted = (rec: MedicalRecordMeta) =>
  Array.isArray(rec.authorizedHospitals) && rec.authorizedHospitals.includes('Org3MSP');

const formatTime = (t: string) => (t ? new Date(t).toLocaleString() : '-');

const handleAccountChange = (user: UserAccount) => {
  currentDoctor.value = user;
};

const loadRecords = async () => {
  loading.value = true;
  try {
    const res = await hospitalBApi.listRecords({
      pageSize: 50,
      authFilter: authFilter.value,
    });
    records.value = res.records || [];
  } catch (err: any) {
    message.error(err.message || '加载链上病历索引失败');
  } finally {
    loading.value = false;
  }
};

const handleAccessRecord = async (rec: MedicalRecordMeta) => {
  accessingId.value = rec.id;
  try {
    const detail = await hospitalBApi.accessRecord(rec.id, {
      doctorId: currentDoctor.value?.username || 'doc_zhao',
      doctorName: currentDoctor.value?.realName || '赵明远 主任医师',
    });
    activeDetail.value = detail;
    showDetailModal.value = true;
  } catch (err: any) {
    if (err.code === 403) {
      deniedPayload.value = (err.data as AccessDeniedPayload) || {
        recordId: rec.id,
        authStatus: 'REVOKED',
        reason: err.message || '无有效访问授权',
      };
      showDeniedModal.value = true;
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

onMounted(() => {
  loadRecords();
});
</script>
