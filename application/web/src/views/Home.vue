<template>
  <div class="home">
    <div class="home-page-header">
      <h1 class="page-title">基于 Hyperledger Fabric 的跨医院电子病历授权共享系统</h1>
      <p class="page-description">
        链上脱敏索引与 SHA-256 哈希存证 · 患者限时动态授权控制 · 链下 SQLite AES-256-GCM 认证加密 · 三步原子验权防篡改
      </p>
    </div>

    <div class="home-content">
      <router-link to="/hospital-a" class="card">
        <div class="card-icon hospital-a">
          <MedicineBoxOutlined />
        </div>
        <div class="card-title">医院甲端（Org1MSP）</div>
        <div class="card-badge"><a-tag color="blue">病历录入与上链存证方</a-tag></div>
        <div class="card-description">
          录入患者临床病历，先经 AES-256-GCM 认证加密存入 SQLite，再将脱敏索引与载荷 SHA-256 哈希写入联盟链
        </div>
      </router-link>

      <router-link to="/patient" class="card">
        <div class="card-icon patient">
          <SafetyCertificateOutlined />
        </div>
        <div class="card-title">患者个人端（Org2MSP）</div>
        <div class="card-badge"><a-tag color="green">数据主权与限时授权方</a-tag></div>
        <div class="card-description">
          查看本人名下电子病历，按需向医院乙授予限时调阅权限，到期自动失效，也可随时一键撤销访问授权
        </div>
      </router-link>

      <router-link to="/hospital-b" class="card">
        <div class="card-icon hospital-b">
          <BankOutlined />
        </div>
        <div class="card-title">医院乙端（Org3MSP）</div>
        <div class="card-badge"><a-tag color="purple">跨院协同调阅核验方</a-tag></div>
        <div class="card-description">
          检索链上脱敏病历索引，调阅时依次执行链上只读预检、链下 GCM 解密与 SHA-256 比对、链上原子复核记账
        </div>
      </router-link>

      <router-link to="/audit-logs" class="card">
        <div class="card-icon audit">
          <AuditOutlined />
        </div>
        <div class="card-title">链上审计日志</div>
        <div class="card-badge"><a-tag color="orange">全流程不可篡改追溯</a-tag></div>
        <div class="card-description">
          实时追踪病历登记、患者定时授权、撤权、跨院调阅、越权与过期拦截及链下数据篡改告警等全部链上记录
        </div>
      </router-link>
    </div>
  </div>
</template>

<script setup lang="ts">
import {
  MedicineBoxOutlined,
  SafetyCertificateOutlined,
  BankOutlined,
  AuditOutlined,
} from '@ant-design/icons-vue';
</script>

<style scoped>
.home {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  background-color: #f0f2f5;
}

.home-page-header {
  padding: 28px 24px;
  background-color: #fff;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.08);
  text-align: center;
}

.page-title {
  font-size: 26px;
  font-weight: 600;
  color: rgba(0, 0, 0, 0.88);
  margin: 0;
}

.page-description {
  font-size: 15px;
  color: rgba(0, 0, 0, 0.55);
  margin: 10px 0 0 0;
}

.home-content {
  flex: 1;
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 22px;
  padding: 28px;
}

.card {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 28px 22px;
  border-radius: 10px;
  background-color: #fff;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.08);
  transition: all 0.25s;
  cursor: pointer;
  text-decoration: none;
  color: rgba(0, 0, 0, 0.85);
}

.card:hover {
  box-shadow: 0 8px 20px rgba(24, 144, 255, 0.16);
  transform: translateY(-3px);
}

.card-icon {
  font-size: 46px;
  margin-bottom: 14px;
}

.card-icon.hospital-a {
  color: #1890ff;
}

.card-icon.patient {
  color: #52c41a;
}

.card-icon.hospital-b {
  color: #722ed1;
}

.card-icon.audit {
  color: #fa8c16;
}

.card-title {
  font-size: 19px;
  font-weight: 600;
  margin-bottom: 8px;
  color: rgba(0, 0, 0, 0.88);
}

.card-badge {
  margin-bottom: 12px;
}

.card-description {
  font-size: 13.5px;
  line-height: 1.65;
  color: rgba(0, 0, 0, 0.55);
  text-align: center;
}

@media (max-width: 1100px) {
  .home-content {
    grid-template-columns: repeat(2, 1fr);
  }
}

@media (max-width: 640px) {
  .home-content {
    grid-template-columns: 1fr;
  }
}
</style>
