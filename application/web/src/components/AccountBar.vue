<template>
  <div class="account-bar">
    <a-tag color="blue" class="account-tag" v-if="currentUser">
      <UserOutlined />
      <span style="margin-left: 4px;">
        {{ currentUser.realName }}（{{ currentUser.username }}）
      </span>
    </a-tag>
    <a-button size="small" @click="showModal = true">
      切换 / 注册账号
    </a-button>

    <a-modal
      v-model:visible="showModal"
      :title="`账号登录与注册（${roleTitle} · SQLite 认证）`"
      :footer="null"
      :width="460"
    >
      <a-tabs v-model:activeKey="activeTab">
        <a-tab-pane key="login" tab="账号登录">
          <div style="margin-bottom: 12px;">
            <span style="font-size: 12.5px; color: rgba(0,0,0,0.55);">快速填充预置测试账号（默认密码 123456）：</span>
            <div style="margin-top: 6px; display: flex; gap: 8px; flex-wrap: wrap;">
              <a-tag
                v-for="u in presetUsers"
                :key="u.username"
                color="processing"
                style="cursor: pointer;"
                @click="fillPreset(u.username)"
              >
                {{ u.realName }} ({{ u.username }})
              </a-tag>
            </div>
          </div>

          <a-form layout="vertical" @finish="handleLogin" :model="loginForm">
            <a-form-item label="用户名" name="username" :rules="[{ required: true, message: '请输入用户名' }]">
              <a-input v-model:value="loginForm.username" placeholder="请输入账号" />
            </a-form-item>
            <a-form-item label="密码" name="password" :rules="[{ required: true, message: '请输入密码' }]">
              <a-input-password v-model:value="loginForm.password" placeholder="默认密码 123456" />
            </a-form-item>
            <a-button type="primary" html-type="submit" block :loading="submitting">
              验证并登录
            </a-button>
          </a-form>
        </a-tab-pane>

        <a-tab-pane key="register" tab="注册新账号">
          <a-form layout="vertical" @finish="handleRegister" :model="regForm">
            <a-form-item label="用户名" name="username" :rules="[{ required: true, message: '请输入新用户名' }]">
              <a-input v-model:value="regForm.username" placeholder="例如: patient_li 或 doc_wang" />
            </a-form-item>
            <a-form-item label="真实姓名" name="realName" :rules="[{ required: true, message: '请输入真实姓名' }]">
              <a-input v-model:value="regForm.realName" placeholder="例如: 李明" />
            </a-form-item>
            <a-form-item v-if="role !== 'PATIENT'" label="所属科室" name="department">
              <a-input v-model:value="regForm.department" placeholder="例如: 内分泌科" />
            </a-form-item>
            <a-form-item label="登录密码" name="password" :rules="[{ required: true, message: '请设置密码' }]">
              <a-input-password v-model:value="regForm.password" placeholder="设置登录密码" />
            </a-form-item>
            <a-button type="primary" html-type="submit" block :loading="submitting">
              写入 SQLite 并登录
            </a-button>
          </a-form>
        </a-tab-pane>
      </a-tabs>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue';
import { message } from 'ant-design-vue';
import { UserOutlined } from '@ant-design/icons-vue';
import { authApi } from '../api';
import type { UserAccount } from '../types';

const props = defineProps<{
  role: 'HOSPITAL_A' | 'PATIENT' | 'HOSPITAL_B';
}>();

const emit = defineEmits<{
  (e: 'change', user: UserAccount): void;
}>();

const currentUser = ref<UserAccount | null>(null);
const presetUsers = ref<UserAccount[]>([]);
const showModal = ref(false);
const activeTab = ref('login');
const submitting = ref(false);

const defaultUsernameMap: Record<string, string> = {
  HOSPITAL_A: 'doc_chen',
  PATIENT: 'patient_zhang',
  HOSPITAL_B: 'doc_zhao',
};

const roleTitle = computed(() => {
  if (props.role === 'HOSPITAL_A') return '医院甲 Org1MSP';
  if (props.role === 'PATIENT') return '患者端 Org2MSP';
  return '医院乙 Org3MSP';
});

const loginForm = reactive({
  username: defaultUsernameMap[props.role],
  password: '123456',
});

const regForm = reactive({
  username: '',
  realName: '',
  department: '',
  password: '',
});

const storageKey = computed(() => `emr_user_${props.role}`);

const setActiveUser = (u: UserAccount) => {
  currentUser.value = u;
  sessionStorage.setItem(storageKey.value, JSON.stringify(u));
  emit('change', u);
};

const loadPresetUsers = async () => {
  try {
    presetUsers.value = await authApi.listUsers(props.role);
  } catch (err) {
    console.error('获取预置账号失败：', err);
  }
};

const fillPreset = (username: string) => {
  loginForm.username = username;
  loginForm.password = '123456';
};

const handleLogin = async () => {
  submitting.value = true;
  try {
    const user = await authApi.login({
      username: loginForm.username,
      password: loginForm.password,
      role: props.role,
    });
    setActiveUser(user);
    message.success(`已切换至账号：${user.realName} (${user.username})`);
    showModal.value = false;
  } catch (err: any) {
    message.error(err.message || '登录失败');
  } finally {
    submitting.value = false;
  }
};

const handleRegister = async () => {
  submitting.value = true;
  try {
    const user = await authApi.register({
      username: regForm.username,
      password: regForm.password,
      realName: regForm.realName,
      role: props.role,
      department: regForm.department,
    });
    await loadPresetUsers();
    setActiveUser(user);
    message.success(`新账号 ${user.realName} 注册并登录成功`);
    regForm.username = '';
    regForm.realName = '';
    regForm.department = '';
    regForm.password = '';
    showModal.value = false;
  } catch (err: any) {
    message.error(err.message || '注册失败');
  } finally {
    submitting.value = false;
  }
};

onMounted(async () => {
  await loadPresetUsers();
  const cached = sessionStorage.getItem(storageKey.value);
  if (cached) {
    try {
      const parsed = JSON.parse(cached) as UserAccount;
      if (parsed && parsed.role === props.role) {
        setActiveUser(parsed);
        return;
      }
    } catch {
      // ignore invalid cache
    }
  }
  // 自动使用默认预置账号向 SQLite 认证登录
  try {
    const user = await authApi.login({
      username: defaultUsernameMap[props.role],
      password: '123456',
      role: props.role,
    });
    setActiveUser(user);
  } catch (err) {
    console.error('自动认证默认账号失败：', err);
  }
});
</script>

<style scoped>
.account-bar {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.account-tag {
  font-size: 13px;
  padding: 3px 10px;
  margin-right: 0;
}
</style>
