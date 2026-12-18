import { createRouter, createWebHistory } from 'vue-router';

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/',
      component: () => import('../views/Home.vue'),
    },
    {
      path: '/hospital-a',
      component: () => import('../views/HospitalA.vue'),
    },
    {
      path: '/patient',
      component: () => import('../views/Patient.vue'),
    },
    {
      path: '/hospital-b',
      component: () => import('../views/HospitalB.vue'),
    },
    {
      path: '/audit-logs',
      component: () => import('../views/AuditLogs.vue'),
    },
  ],
});

export default router;
