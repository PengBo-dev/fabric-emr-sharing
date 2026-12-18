<template>
  <div>
    <a-tooltip title="打开区块链浏览器">
      <div class="block-icon" @click="openDrawer">
        <ApartmentOutlined />
      </div>
    </a-tooltip>

    <a-drawer
      v-model:visible="visible"
      title="区块信息（Hyperledger Fabric 实时账本）"
      placement="right"
      :width="960"
      :closable="true"
    >
      <div class="block-container">
        <div class="block-header">
          <h3>区块列表（{{ orgLabel }}）</h3>
          <a-pagination
            v-model:current="query.pageNum"
            v-model:pageSize="query.pageSize"
            :total="total"
            :show-total="(t: number) => `共 ${t} 个区块`"
            :page-size-options="['5', '10', '20', '50']"
            show-size-changer
            @change="handlePageChange"
          />
        </div>

        <div class="block-list">
          <a-card v-for="block in blocks" :key="block.block_num" class="block-item">
            <template #title>
              <div class="block-item-header">
                <span class="block-number">区块 #{{ block.block_num }}</span>
                <span class="block-time">{{ new Date(block.save_time).toLocaleString() }}</span>
              </div>
            </template>
            <div class="block-item-content">
              <div class="block-field">
                <span class="field-label">区块哈希：</span>
                <a-tooltip :title="block.block_hash">
                  <span class="field-value hash">{{ block.block_hash }}</span>
                </a-tooltip>
                <a-tooltip title="点击复制">
                  <CopyOutlined class="copy-icon" @click="copyToClipboard(block.block_hash)" />
                </a-tooltip>
              </div>
              <div class="block-field">
                <span class="field-label">数据哈希：</span>
                <a-tooltip :title="block.data_hash">
                  <span class="field-value hash">{{ block.data_hash }}</span>
                </a-tooltip>
                <a-tooltip title="点击复制">
                  <CopyOutlined class="copy-icon" @click="copyToClipboard(block.data_hash)" />
                </a-tooltip>
              </div>
              <div class="block-field">
                <span class="field-label">前块哈希：</span>
                <a-tooltip :title="block.prev_hash">
                  <span class="field-value hash">{{ block.prev_hash || '创世区块（无前块哈希）' }}</span>
                </a-tooltip>
                <a-tooltip v-if="block.prev_hash" title="点击复制">
                  <CopyOutlined class="copy-icon" @click="copyToClipboard(block.prev_hash)" />
                </a-tooltip>
              </div>
              <div class="block-field">
                <span class="field-label">交易数量：</span>
                <span class="field-value">{{ block.tx_count }}</span>
              </div>
            </div>
          </a-card>
        </div>
      </div>
    </a-drawer>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive } from 'vue';
import { ApartmentOutlined, CopyOutlined } from '@ant-design/icons-vue';
import type { BlockData, BlockQueryResult } from '../types';
import { copyToClipboard } from '../utils';

const props = defineProps<{
  orgLabel: string;
  fetcher: (params: { pageSize?: number; pageNum?: number }) => Promise<BlockQueryResult>;
}>();

const visible = ref(false);
const blocks = ref<BlockData[]>([]);
const total = ref(0);
const query = reactive({
  pageSize: 10,
  pageNum: 1,
});

const fetchBlocks = async () => {
  try {
    const res = await props.fetcher({
      pageSize: query.pageSize,
      pageNum: query.pageNum,
    });
    blocks.value = res.blocks || [];
    total.value = res.total || 0;
  } catch (err) {
    console.error('加载区块列表失败：', err);
  }
};

const openDrawer = async () => {
  visible.value = true;
  await fetchBlocks();
};

const handlePageChange = async (page: number, pageSize: number) => {
  query.pageNum = page;
  query.pageSize = pageSize;
  await fetchBlocks();
};
</script>
