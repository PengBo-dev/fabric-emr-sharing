<template>
  <div class="emr-page">
    <div class="app-page-header">
      <a-page-header
        title="患者个人中心 · 病历授权与主权管理"
        sub-title="Org2MSP · 按需授予医院乙限时调阅权，到期自动失效或随时一键撤权"
        @back="() => $router.push('/')"
      >
        <template #extra>
          <div class="header-extra-wrap">
            <AccountBar role="PATIENT" @change="handleAccountChange" />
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
          <span>
            我的电子病历与跨院限时授权列表
            <a-tag v-if="currentPatient" color="cyan" style="margin-left: 8px;">
              患者：{{ currentPatient.realName }}（{{ currentPatient.patientCode || currentPatient.username }}）
            </a-tag>
          </span>
        </template>

        <template #extra>
          <div class="card-extra">
            <a-input-search
              v-model:value="keyword"
              placeholder="输入病历编号或诊断过滤"
              style="width: 230px"
              allow-clear
            />
            <a-radio-group v-model:value="authFilter" button-style="solid" @change="loadRecords">
              <a-radio-button value="">全部</a-radio-button>
              <a-radio-button value="GRANTED">已授权</a-radio-button>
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
            :pagination="{ pageSize: 8, showTotal: (t: number) => `共 ${t} 份个人病历` }"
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

              <template v-else-if="column.key === 'hospitalDept'">
                {{ record.sourceHospital }} · {{ record.department }}
              </template>

              <template v-else-if="column.key === 'diagnosisTitle'">
                <a-tag v-if="record.integrityOk === false" color="error">
                  链下完整性异常，请点右侧“查看病历”
                </a-tag>
                <span v-else>{{ record.diagnosisTitle }}</span>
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
                <a-tag v-if="record.hospitalBAuthStatus === 'GRANTED'" color="success">
                  已授权医院乙（至 {{ formatShortTime(record.hospitalBExpiresAt) }}）
                </a-tag>
                <a-tag v-else-if="record.hospitalBAuthStatus === 'EXPIRED'" color="orange">
                  授权已过期
                </a-tag>
                <a-tag v-else-if="record.hospitalBAuthStatus === 'REVOKED'" color="volcano">
                  已撤销授权
                </a-tag>
                <a-tag v-else color="default">
                  未授权
                </a-tag>
              </template>

              <template v-else-if="column.key === 'updateTime'">
                <span>{{ formatTime(record.updateTime) }}</span>
              </template>

              <template v-else-if="column.key === 'action'">
                <a-space>
                  <a-button
                    size="small"
                    :loading="viewingId === record.id"
                    @click="handleViewRecord(record)"
                  >
                    查看病历
                  </a-button>

                  <a-button
                    v-if="record.hospitalBAuthStatus !== 'GRANTED'"
                    type="primary"
                    size="small"
                    :loading="operatingId === record.id"
                    @click="openGrantModal(record)"
                  >
                    授权医院乙
                  </a-button>

                  <a-button
                    v-else
                    type="primary"
                    danger
                    size="small"
                    :loading="operatingId === record.id"
                    @click="handleRevoke(record)"
                  >
                    撤销医院乙授权
                  </a-button>
                </a-space>
              </template>
            </template>
          </a-table>
        </div>
      </a-card>
    </div>

    <!-- 限时授权弹窗 -->
    <a-modal
      v-model:visible="showGrantModal"
      title="授予医院乙（Org3MSP）临时病历调阅权限"
      :width="520"
      :confirmLoading="grantSubmitting"
      ok-text="确认授权上链"
      cancel-text="取消"
      @ok="handleGrantConfirm"
    >
      <div v-if="grantTarget">
        <a-descriptions bordered size="small" :column="1" style="margin-bottom: 16px;">
          <a-descriptions-item label="病历编号">{{ grantTarget.id }}</a-descriptions-item>
          <a-descriptions-item label="诊断摘要">{{ grantTarget.diagnosisTitle }}</a-descriptions-item>
          <a-descriptions-item label="被授权机构">医院乙（Org3MSP）</a-descriptions-item>
        </a-descriptions>

        <div style="margin-bottom: 8px; font-weight: 600;">选择本次授权有效期（链上确定性时间戳自动校验到期）：</div>
        <a-radio-group v-model:value="grantDuration" style="display: flex; flex-direction: column; gap: 8px;">
          <a-radio :value="1">1 分钟（用于快速验证授权到期自动拦截）</a-radio>
          <a-radio :value="60">1 小时（临时急诊会诊）</a-radio>
          <a-radio :value="1440">24 小时（推荐：常规跨院复诊）</a-radio>
          <a-radio :value="4320">72 小时（多学科联合会诊）</a-radio>
          <a-radio :value="10080">7 天（住院转诊周期）</a-radio>
        </a-radio-group>
      </div>
    </a-modal>

    <RecordDetailModal
      :visible="showDetailModal"
      :detail="activeDetail"
      modal-title="患者本人电子病历详情（链下解密与哈希核验通过）"
      @close="showDetailModal = false"
    />

    <TamperAlertModal
      :visible="showTamperModal"
      :payload="tamperPayload"
      @close="showTamperModal = false"
    />

    <BlockDrawer org-label="患者端 Org2MSP" :fetcher="patientApi.getBlockList" />
  </div>
</template>

<script setup lang="ts">
import { ref, computed } from 'vue';
import { message } from 'ant-design-vue';
import { ReloadOutlined, CopyOutlined, AuditOutlined } from '@ant-design/icons-vue';
import { patientApi } from '../api';
import type {
  DataTamperedPayload,
  MedicalRecordMeta,
  UserAccount,
  VerifiedRecordDetail,
} from '../types';
import { copyToClipboard, fetchAllRecordPages } from '../utils';
import AccountBar from '../components/AccountBar.vue';
import BlockDrawer from '../components/BlockDrawer.vue';
import RecordDetailModal from '../components/RecordDetailModal.vue';
import TamperAlertModal from '../components/TamperAlertModal.vue';

const currentPatient = ref<UserAccount | null>(null);
const records = ref<MedicalRecordMeta[]>([]);
const loading = ref(false);
const authFilter = ref('');
const keyword = ref('');

const operatingId = ref('');
const viewingId = ref('');

const showGrantModal = ref(false);
const grantTarget = ref<MedicalRecordMeta | null>(null);
const grantDuration = ref<number>(1440);
const grantSubmitting = ref(false);

const showDetailModal = ref(false);
const activeDetail = ref<VerifiedRecordDetail | null>(null);
const showTamperModal = ref(false);
const tamperPayload = ref<DataTamperedPayload | null>(null);

const columns = [
  { title: '病历编号', dataIndex: 'id', key: 'id', width: 175 },
  { title: '录入医院 / 科室', key: 'hospitalDept', width: 155 },
  { title: '主诊医生', dataIndex: 'doctorName', key: 'doctorName', width: 125 },
  { title: '诊断摘要（本人解密可见）', dataIndex: 'diagnosisTitle', key: 'diagnosisTitle', width: 260, ellipsis: true },
  { title: '链上存证 SHA-256 哈希', dataIndex: 'contentHash', key: 'contentHash', width: 175 },
  { title: '对医院乙授权状态与有效期', key: 'authStatus', width: 200 },
  { title: '更新时间', dataIndex: 'updateTime', key: 'updateTime', width: 165 },
  { title: '数据主权操作', key: 'action', width: 210, fixed: 'right' as const },
];

const filteredRecords = computed(() => {
  const kw = keyword.value.trim().toLowerCase();
  if (!kw) return records.value;
  return records.value.filter(
    (r) =>
      r.id.toLowerCase().includes(kw) ||
      r.diagnosisTitle.toLowerCase().includes(kw) ||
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
  if (!currentPatient.value) return;
  loading.value = true;
  try {
    const res = await fetchAllRecordPages(
      patientApi.listRecords,
      { authFilter: authFilter.value },
      50
    );
    records.value = res.records;
  } catch (err: any) {
    message.error(err.message || '加载个人病历列表失败');
  } finally {
    loading.value = false;
  }
};

const handleAccountChange = (user: UserAccount) => {
  currentPatient.value = user;
  loadRecords();
};

const openGrantModal = (rec: MedicalRecordMeta) => {
  grantTarget.value = rec;
  grantDuration.value = 1440;
  showGrantModal.value = true;
};

const handleGrantConfirm = async () => {
  if (!grantTarget.value) return;
  grantSubmitting.value = true;
  operatingId.value = grantTarget.value.id;
  try {
    await patientApi.grantAccess(grantTarget.value.id, {
      durationMinutes: grantDuration.value,
    });
    message.success(`已向医院乙（Org3MSP）授予病历 ${grantTarget.value.id} 的限时调阅权限！`);
    showGrantModal.value = false;
    await loadRecords();
  } catch (err: any) {
    message.error(err.message || '授权失败');
  } finally {
    grantSubmitting.value = false;
    operatingId.value = '';
  }
};

const handleRevoke = async (rec: MedicalRecordMeta) => {
  if (!currentPatient.value) return;
  operatingId.value = rec.id;
  try {
    await patientApi.revokeAccess(rec.id);
    message.success(`已成功撤销医院乙对病历 ${rec.id} 的调阅权限！`);
    await loadRecords();
  } catch (err: any) {
    message.error(err.message || '撤销授权失败');
  } finally {
    operatingId.value = '';
  }
};

const handleViewRecord = async (rec: MedicalRecordMeta) => {
  if (!currentPatient.value) return;
  viewingId.value = rec.id;
  try {
    const detail = await patientApi.viewRecord(rec.id);
    activeDetail.value = detail;
    showDetailModal.value = true;
  } catch (err: any) {
    if (err.code === 4091 && err.data) {
      tamperPayload.value = err.data as DataTamperedPayload;
      showTamperModal.value = true;
    } else {
      message.error(err.message || '查看病历失败');
    }
  } finally {
    viewingId.value = '';
  }
};
</script>
