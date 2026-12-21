<template>
  <div class="emr-page">
    <div class="app-page-header">
      <a-page-header
        title="医院甲 · 电子病历登记工作站"
        sub-title="Org1MSP · 载荷 AES-256-GCM 加密入库 + 链上脱敏索引与 SHA-256 哈希存证"
        @back="() => $router.push('/')"
      >
        <template #extra>
          <div class="header-extra-wrap">
            <AccountBar role="HOSPITAL_A" @change="handleAccountChange" />
            <a-button @click="$router.push('/audit-logs')">
              <template #icon><AuditOutlined /></template>
              审计日志
            </a-button>
            <a-button type="primary" @click="openCreateModal">
              <template #icon><PlusOutlined /></template>
              录入新病历
            </a-button>
          </div>
        </template>
      </a-page-header>
    </div>

    <div class="app-content">
      <a-card :bordered="false">
        <template #title>
          <span>本院已登记上链病历列表（共 {{ totalCount }} 份）</span>
        </template>
        <template #extra>
          <div class="card-extra">
            <a-input-search
              v-model:value="keyword"
              placeholder="按病历编号 / 患者 / 诊断过滤"
              style="width: 250px"
              allow-clear
            />
            <a-radio-group v-model:value="authFilter" button-style="solid" @change="loadRecords">
              <a-radio-button value="">全部</a-radio-button>
              <a-radio-button value="GRANTED">已授权医院乙</a-radio-button>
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
            :pagination="{ pageSize: 8, showTotal: (t: number) => `当前展示 ${t} 份 / 链上共 ${totalCount} 份` }"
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
                <span>{{ record.patientName }}</span>
                <span style="color: rgba(0,0,0,0.45); font-size: 12px;">（{{ record.patientCode || record.patientId }}）</span>
              </template>

              <template v-else-if="column.key === 'diagnosisTitle'">
                <a-tag v-if="record.integrityOk === false" color="error">
                  链下完整性异常，请点右侧“查看本院病历原文”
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
                <a-tag v-if="record.hospitalBAuthStatus === 'GRANTED'" color="green">
                  已授权（至 {{ formatShortTime(record.hospitalBExpiresAt) }}）
                </a-tag>
                <a-tag v-else-if="record.hospitalBAuthStatus === 'EXPIRED'" color="orange">
                  授权已过期
                </a-tag>
                <a-tag v-else-if="record.hospitalBAuthStatus === 'REVOKED'" color="volcano">
                  已撤销授权
                </a-tag>
                <a-tag v-else color="default">未授权跨院</a-tag>
              </template>

              <template v-else-if="column.key === 'createTime'">
                <span>{{ formatTime(record.createTime) }}</span>
              </template>

              <template v-else-if="column.key === 'action'">
                <a-button
                  type="link"
                  size="small"
                  :loading="viewingId === record.id"
                  @click="handleViewRecord(record)"
                >
                  查看本院病历原文
                </a-button>
              </template>
            </template>
          </a-table>
        </div>
      </a-card>
    </div>

    <!-- 录入电子病历弹窗 -->
    <a-modal
      v-model:visible="showCreateModal"
      title="录入电子病历（AES-256-GCM 加密入库 + 链上脱敏存证）"
      :width="680"
      :confirmLoading="submitting"
      ok-text="加密入库并上链存证"
      cancel-text="取消"
      @ok="handleCreateSubmit"
    >
      <a-form ref="formRef" :model="formState" :rules="rules" layout="vertical">
        <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 12px;">
          <span style="font-size: 13px; color: rgba(0,0,0,0.55);">
            录入医师（JWT 绑定）：<strong>{{ currentDoctor?.realName || '-' }}</strong>
          </span>
          <a-button size="small" type="dashed" @click="fillSampleEMR">
            <template #icon><ReloadOutlined /></template>
            一键填充模拟临床病历
          </a-button>
        </div>

        <a-row :gutter="16">
          <a-col :span="12">
            <a-form-item label="就诊患者（关联 SQLite 患者账号）" name="patientId">
              <a-select v-model:value="formState.patientId" placeholder="请选择就诊患者">
                <a-select-option v-for="p in patientOptions" :key="p.username" :value="p.username">
                  {{ p.realName }}（{{ p.patientCode || p.username }}）
                </a-select-option>
              </a-select>
            </a-form-item>
          </a-col>
          <a-col :span="12">
            <a-form-item label="就诊科室" name="department">
              <a-select v-model:value="formState.department" placeholder="请选择就诊科室">
                <a-select-option value="心血管内科">心血管内科</a-select-option>
                <a-select-option value="呼吸内科">呼吸内科</a-select-option>
                <a-select-option value="神经内科">神经内科</a-select-option>
                <a-select-option value="消化内科">消化内科</a-select-option>
                <a-select-option value="骨科">骨科</a-select-option>
              </a-select>
            </a-form-item>
          </a-col>
        </a-row>

        <a-form-item label="临床诊断摘要（随正文一并 AES-256-GCM 加密存于链下，不上链明文）" name="diagnosisTitle">
          <a-input
            v-model:value="formState.diagnosisTitle"
            placeholder="例如：原发性高血压 II 级（高危组）"
          />
        </a-form-item>

        <a-form-item label="完整病历正文（载荷整体算 SHA-256 上链，AES-256-GCM 加密入 SQLite）" name="content">
          <a-textarea
            v-model:value="formState.content"
            :rows="6"
            placeholder="请输入包含主诉、现病史、检查结果、诊断意见与处方医嘱的完整病历正文..."
          />
        </a-form-item>

        <div class="form-tips">
          <InfoCircleOutlined style="color: #1890ff; margin-right: 8px; margin-top: 3px;" />
          <span>
            隐私与一致性机制：患者真实姓名、诊断摘要与病历正文<strong>全部不明文上链</strong>；后端先将载荷以 AES-256-GCM 写入 SQLite，再将脱敏姓名、科室与 64 位 SHA-256 指纹写入 Fabric 账本，若上链失败自动回滚 SQLite。
          </span>
        </div>
      </a-form>
    </a-modal>

    <RecordDetailModal
      :visible="showDetailModal"
      :detail="activeDetail"
      modal-title="医院甲本院病历查阅（含链下 GCM 解密与 SHA-256 核验）"
      @close="showDetailModal = false"
    />

    <TamperAlertModal
      :visible="showTamperModal"
      :payload="tamperPayload"
      @close="showTamperModal = false"
    />

    <BlockDrawer org-label="医院甲 Org1MSP" :fetcher="hospitalAApi.getBlockList" />
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed } from 'vue';
import { message, type FormInstance } from 'ant-design-vue';
import {
  PlusOutlined,
  ReloadOutlined,
  CopyOutlined,
  InfoCircleOutlined,
  AuditOutlined,
} from '@ant-design/icons-vue';
import { authApi, hospitalAApi } from '../api';
import type {
  DataTamperedPayload,
  MedicalRecordMeta,
  UserAccount,
  VerifiedRecordDetail,
} from '../types';
import { copyToClipboard, fetchAllRecordPages, generateRecordID, generateSampleEMR } from '../utils';
import AccountBar from '../components/AccountBar.vue';
import BlockDrawer from '../components/BlockDrawer.vue';
import RecordDetailModal from '../components/RecordDetailModal.vue';
import TamperAlertModal from '../components/TamperAlertModal.vue';

const currentDoctor = ref<UserAccount | null>(null);
const patientOptions = ref<UserAccount[]>([]);

const records = ref<MedicalRecordMeta[]>([]);
const totalCount = ref(0);
const loading = ref(false);
const authFilter = ref('');
const keyword = ref('');

const showCreateModal = ref(false);
const submitting = ref(false);
const formRef = ref<FormInstance>();

const formState = reactive({
  patientId: 'patient_zhang',
  department: '心血管内科',
  diagnosisTitle: '',
  content: '',
});

const rules = {
  patientId: [{ required: true, message: '请选择就诊患者' }],
  department: [{ required: true, message: '请选择就诊科室' }],
  diagnosisTitle: [{ required: true, message: '请输入诊断摘要' }],
  content: [{ required: true, message: '请输入完整病历正文' }],
};

const showDetailModal = ref(false);
const activeDetail = ref<VerifiedRecordDetail | null>(null);
const viewingId = ref('');

const showTamperModal = ref(false);
const tamperPayload = ref<DataTamperedPayload | null>(null);

const columns = [
  { title: '病历编号', dataIndex: 'id', key: 'id', width: 175 },
  { title: '患者', key: 'patient', width: 140 },
  { title: '就诊科室', dataIndex: 'department', key: 'department', width: 110 },
  { title: '诊断摘要（链下解密）', dataIndex: 'diagnosisTitle', key: 'diagnosisTitle', width: 305, ellipsis: true },
  { title: '主诊医生', dataIndex: 'doctorName', key: 'doctorName', width: 125 },
  { title: '链上载荷 SHA-256 哈希', dataIndex: 'contentHash', key: 'contentHash', width: 170 },
  { title: '跨院授权状态', key: 'authStatus', width: 165 },
  { title: '登记时间', dataIndex: 'createTime', key: 'createTime', width: 150 },
  { title: '操作', key: 'action', width: 135, fixed: 'right' as const },
];

const filteredRecords = computed(() => {
  const kw = keyword.value.trim().toLowerCase();
  if (!kw) return records.value;
  return records.value.filter(
    (r) =>
      r.id.toLowerCase().includes(kw) ||
      r.patientName.toLowerCase().includes(kw) ||
      (r.patientCode || r.patientId).toLowerCase().includes(kw) ||
      r.diagnosisTitle.toLowerCase().includes(kw)
  );
});

const formatTime = (t?: string) => (t ? new Date(t).toLocaleString() : '-');
const formatShortTime = (t?: string) => {
  if (!t) return '-';
  const d = new Date(t);
  return `${String(d.getMonth() + 1).padStart(2, '0')}/${String(d.getDate()).padStart(2, '0')} ${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
};

const loadPatients = async () => {
  try {
    patientOptions.value = await authApi.listPatients();
    if (patientOptions.value.length > 0) {
      const target =
        patientOptions.value.find((p) => p.username === formState.patientId) || patientOptions.value[0];
      formState.patientId = target.username;
    }
  } catch (err) {
    console.error('加载患者账号列表失败：', err);
  }
};

const loadRecords = async () => {
  loading.value = true;
  try {
    const res = await fetchAllRecordPages(
      hospitalAApi.listRecords,
      { authFilter: authFilter.value },
      50
    );
    records.value = res.records;
    totalCount.value = res.recordsCount;
  } catch (err: any) {
    message.error(err.message || '加载病历列表失败');
  } finally {
    loading.value = false;
  }
};

const handleAccountChange = (user: UserAccount) => {
  currentDoctor.value = user;
  loadPatients();
  loadRecords();
};

const openCreateModal = async () => {
  await loadPatients();
  showCreateModal.value = true;
};

const fillSampleEMR = () => {
  const sample = generateSampleEMR();
  formState.department = sample.department;
  formState.diagnosisTitle = sample.diagnosisTitle;
  formState.content = sample.content;
};

const handleCreateSubmit = () => {
  formRef.value?.validate().then(async () => {
    submitting.value = true;
    try {
      const res = await hospitalAApi.createRecord({
        id: generateRecordID(),
        patientId: formState.patientId,
        department: formState.department,
        diagnosisTitle: formState.diagnosisTitle,
        content: formState.content,
      });
      message.success(`病历 ${res.id} 已加密存入 SQLite 并完成脱敏哈希上链！`);
      showCreateModal.value = false;
      formState.diagnosisTitle = '';
      formState.content = '';
      await loadRecords();
    } catch (err: any) {
      message.error(err.message || '录入病历失败');
    } finally {
      submitting.value = false;
    }
  });
};

const handleViewRecord = async (rec: MedicalRecordMeta) => {
  viewingId.value = rec.id;
  try {
    const detail = await hospitalAApi.viewRecord(rec.id);
    activeDetail.value = detail;
    showDetailModal.value = true;
  } catch (err: any) {
    if (err.code === 4091 && err.data) {
      tamperPayload.value = err.data as DataTamperedPayload;
      showTamperModal.value = true;
    } else {
      message.error(err.message || '读取病历失败');
    }
  } finally {
    viewingId.value = '';
  }
};
</script>
