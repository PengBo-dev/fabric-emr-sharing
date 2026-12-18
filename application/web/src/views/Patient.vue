<template>
  <div class="emr-page">
    <div class="app-page-header">
      <a-page-header
        title="患者个人中心 · 病历授权与主权管理"
        sub-title="联盟链组织 Org2MSP · 自主向跨院医疗机构（医院乙）授予或撤销病历调阅权"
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
            我的电子病历与跨院授权列表
            <a-tag v-if="currentPatient" color="cyan" style="margin-left: 8px;">
              患者：{{ currentPatient.realName }}（{{ currentPatient.username }}）
            </a-tag>
          </span>
        </template>

        <template #extra>
          <div class="card-extra">
            <a-input-search
              v-model:value="keyword"
              placeholder="输入病历编号或诊断过滤"
              style="width: 250px"
              allow-clear
            />
            <a-radio-group v-model:value="authFilter" button-style="solid" @change="loadRecords">
              <a-radio-button value="">全部</a-radio-button>
              <a-radio-button value="GRANTED">已授权医院乙</a-radio-button>
              <a-radio-button value="UNGRANTED">未授权 / 已撤销</a-radio-button>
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

              <template v-else-if="column.key === 'hospitalDept'">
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
                <a-tag v-if="isHospitalBGranted(record)" color="success">
                  已授权医院乙（Org3MSP）
                </a-tag>
                <a-tag v-else color="default">
                  未授权 / 已撤销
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
                    v-if="!isHospitalBGranted(record)"
                    type="primary"
                    size="small"
                    :loading="operatingId === record.id"
                    @click="handleGrant(record)"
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
import { copyToClipboard } from '../utils';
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

const showDetailModal = ref(false);
const activeDetail = ref<VerifiedRecordDetail | null>(null);
const showTamperModal = ref(false);
const tamperPayload = ref<DataTamperedPayload | null>(null);

const columns = [
  { title: '病历编号', dataIndex: 'id', key: 'id', width: 190 },
  { title: '录入医院 / 科室', key: 'hospitalDept', width: 165 },
  { title: '主诊医生', dataIndex: 'doctorName', key: 'doctorName', width: 145 },
  { title: '诊断摘要', dataIndex: 'diagnosisTitle', key: 'diagnosisTitle', width: 240, ellipsis: true },
  { title: '链上存证 SHA-256 哈希', dataIndex: 'contentHash', key: 'contentHash', width: 210 },
  { title: '对医院乙授权状态', key: 'authStatus', width: 175 },
  { title: '更新时间', dataIndex: 'updateTime', key: 'updateTime', width: 170 },
  { title: '数据主权操作', key: 'action', width: 230, fixed: 'right' as const },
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

const isHospitalBGranted = (rec: MedicalRecordMeta) =>
  Array.isArray(rec.authorizedHospitals) && rec.authorizedHospitals.includes('Org3MSP');

const formatTime = (t: string) => (t ? new Date(t).toLocaleString() : '-');

const loadRecords = async () => {
  if (!currentPatient.value) return;
  loading.value = true;
  try {
    const res = await patientApi.listRecords({
      pageSize: 50,
      patientId: currentPatient.value.username,
      authFilter: authFilter.value,
    });
    records.value = res.records || [];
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

const handleGrant = async (rec: MedicalRecordMeta) => {
  if (!currentPatient.value) return;
  operatingId.value = rec.id;
  try {
    await patientApi.grantAccess(rec.id, {
      patientId: currentPatient.value.username,
      patientName: currentPatient.value.realName,
    });
    message.success(`已向医院乙（Org3MSP）授予病历 ${rec.id} 的调阅权限！`);
    await loadRecords();
  } catch (err: any) {
    message.error(err.message || '授权失败');
  } finally {
    operatingId.value = '';
  }
};

const handleRevoke = async (rec: MedicalRecordMeta) => {
  if (!currentPatient.value) return;
  operatingId.value = rec.id;
  try {
    await patientApi.revokeAccess(rec.id, {
      patientId: currentPatient.value.username,
      patientName: currentPatient.value.realName,
    });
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
    const detail = await patientApi.viewRecord(rec.id, {
      patientId: currentPatient.value.username,
      patientName: currentPatient.value.realName,
    });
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
