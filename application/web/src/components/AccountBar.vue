<template>
  <div class="account-bar">
    <a-tag color="blue" class="account-tag" v-if="currentUser">
      <UserOutlined />
      <span style="margin-left: 4px;">
        {{ currentUser.realName }}（{{ currentUser.username }}）
      </span>
    </a-tag>
    <a-button size="small" @click="showModal = true">
      {{ role === 'PATIENT' ? '切换 / 注册账号' : '切换账号' }}
    </a-button>

    <a-modal
      v-model:visible="showModal"
      :title="`账号认证（${roleTitle} · JWT 鉴权）`"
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
              验证并签发登录凭证
            </a-button>
          </a-form>
        </a-tab-pane>

        <a-tab-pane v-if="role === 'PATIENT'" key="register" tab="患者自助注册">
          <a-form layout="vertical" @finish="handleRegister" :model="regForm">
            <a-form-item label="用户名" name="username" :rules="[{ required: true, message: '请输入新用户名' }]">
              <a-input v-model:value="regForm.username" placeholder="例如: patient_li" />
            </a-form-item>
            <a-form-item label="真实姓名" name="realName" :rules="[{ required: true, message: '请输入真实姓名' }]">
              <a-input v-model:value="regForm.realName" placeholder="例如: 李明" />
            </a-form-item>
            <a-form-item label="登录密码（至少 6 位）" name="password" :rules="[{ required: true, message: '请设置密码' }]">
              <a-input-password v-model:value="regForm.password" placeholder="设置登录密码" />
            </a-form-item>
            <a-button type="primary" html-type="submit" block :loading="submitting">
              注册患者账号并登录
            </a-button>
          </a-form>
        </a-tab-pane>

        <a-tab-pane v-else key="register-tip" tab="账号说明">
          <a-alert
            type="info"
            show-icon
            message="医生账号不开放自助注册"
            description="为防止未授权人员冒充医院机构人员录入或调阅病历，医院甲与医院乙医生账号仅由所属机构管理员预置分配。"
          />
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

const DEMO_ACCOUNTS: Record<'HOSPITAL_A' | 'PATIENT' | 'HOSPITAL_B', { username: string; realName: string }[]> = {
  HOSPITAL_A: [
    { username: 'doc_chen', realName: '陈建国 主任医师' },
    { username: 'doc_lin', realName: '林晓雯 主治医师' },
  ],
  PATIENT: [
    { username: 'patient_zhang', realName: '张伟' },
    { username: 'patient_wang', realName: '王芳' },
  ],
  HOSPITAL_B: [
    { username: 'doc_zhao', realName: '赵明远 主任医师' },
    { username: 'doc_su', realName: '苏晴 副主任医师' },
  ],
};

const currentUser = ref<UserAccount | null>(null);
const presetUsers = computed(() => DEMO_ACCOUNTS[props.role]);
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
  password: '',
});

const userStorageKey = computed(() => `emr_user_${props.role}`);
const tokenStorageKey = computed(() => `emr_token_${props.role}`);

const setActiveSession = (token: string, u: UserAccount) => {
  sessionStorage.setItem(tokenStorageKey.value, token);
  sessionStorage.setItem(userStorageKey.value, JSON.stringify(u));
  sessionStorage.setItem('emr_active_token', token);
  sessionStorage.setItem('emr_active_role', props.role);
  currentUser.value = u;
  emit('change', u);
};

const fillPreset = (username: string) => {
  loginForm.username = username;
  loginForm.password = '123456';
};

const handleLogin = async () => {
  submitting.value = true;
  try {
    const res = await authApi.login({
      username: loginForm.username,
      password: loginForm.password,
      role: props.role,
    });
    setActiveSession(res.token, res.user);
    message.success(`已切换至账号：${res.user.realName} (${res.user.username})`);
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
    const res = await authApi.register({
      username: regForm.username,
      password: regForm.password,
      realName: regForm.realName,
      role: 'PATIENT',
    });
    setActiveSession(res.token, res.user);
    message.success(`新患者账号 ${res.user.realName} 注册并登录成功`);
    regForm.username = '';
    regForm.realName = '';
    regForm.password = '';
    showModal.value = false;
  } catch (err: any) {
    message.error(err.message || '注册失败');
  } finally {
    submitting.value = false;
  }
};

onMounted(async () => {
  const cachedUser = sessionStorage.getItem(userStorageKey.value);
  const cachedToken = sessionStorage.getItem(tokenStorageKey.value);
  if (cachedUser && cachedToken) {
    try {
      const parsed = JSON.parse(cachedUser) as UserAccount;
      if (parsed && parsed.role === props.role) {
        setActiveSession(cachedToken, parsed);
        return;
      }
    } catch {
      // ignore invalid cache
    }
  }
  try {
    const res = await authApi.login({
      username: defaultUsernameMap[props.role],
      password: '123456',
      role: props.role,
    });
    setActiveSession(res.token, res.user);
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
