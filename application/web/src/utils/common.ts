// 生成UUID
export const generateUUID = () => {
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, function(c) {
    const r = Math.random() * 16 | 0;
    const v = c === 'x' ? r : (r & 0x3 | 0x8);
    return v.toString(16);
  });
};

// 格式化状态文本
export const getStatusText = (status: string) => {
  switch (status) {
    case 'PENDING':
      return '待完成';
    case 'COMPLETED':
      return '已完成';
    case 'NORMAL':
      return '正常';
    case 'IN_TRANSACTION':
      return '交易中';
    default:
      return '未知';
  }
};

// 获取状态对应的颜色
export const getStatusColor = (status: string) => {
  switch (status) {
    case 'PENDING':
      return 'blue';
    case 'COMPLETED':
    case 'NORMAL':
      return 'green';
    case 'IN_TRANSACTION':
      return 'blue';
    default:
      return 'default';
  }
};

// 格式化金额显示
export const formatPrice = (price: number) => {
  return `¥ ${price}`.replace(/\B(?=(\d{3})+(?!\d))/g, ',');
};

// 将时间字符串统一格式化为北京时间（YYYY-MM-DD HH:mm:ss）
export const formatDateTimeCN = (val?: string) => {
  if (!val) return '-';
  const d = new Date(val);
  if (Number.isNaN(d.getTime())) return val;
  const cnMs = d.getTime() + 8 * 3600 * 1000;
  const cn = new Date(cnMs);
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${cn.getUTCFullYear()}-${pad(cn.getUTCMonth() + 1)}-${pad(cn.getUTCDate())} ${pad(cn.getUTCHours())}:${pad(cn.getUTCMinutes())}:${pad(cn.getUTCSeconds())} (UTC+8)`;
};

// 将文本中残留的 RFC3339 UTC 时间（如 2026-12-19T04:18:19Z）统一替换为北京时间
export const normalizeUtcInText = (text?: string) => {
  if (!text) return '';
  return text.replace(/\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z/g, (m) => formatDateTimeCN(m));
};

// 接续后端 bookmark 循环拉取全部病历分页，避免前端写死 50 条截断
export async function fetchAllRecordPages<T, P extends { pageSize?: number; bookmark?: string }>(
  fetcher: (params: P) => Promise<{ records?: T[]; bookmark?: string; recordsCount?: number }>,
  baseParams: Omit<P, 'pageSize' | 'bookmark'>,
  pageSize = 50,
  maxPages = 50
): Promise<{ records: T[]; recordsCount: number }> {
  const all: T[] = [];
  let bookmark = '';
  let totalCount = 0;

  for (let i = 0; i < maxPages; i++) {
    const res = await fetcher({
      ...(baseParams as P),
      pageSize,
      bookmark,
    });
    const batch = res.records || [];
    all.push(...batch);
    if (typeof res.recordsCount === 'number') {
      totalCount = res.recordsCount;
    }
    const nextBookmark = (res.bookmark || '').trim();
    if (!nextBookmark || nextBookmark === bookmark || batch.length === 0) {
      break;
    }
    bookmark = nextBookmark;
  }

  return {
    records: all,
    recordsCount: Math.max(totalCount, all.length),
  };
}
