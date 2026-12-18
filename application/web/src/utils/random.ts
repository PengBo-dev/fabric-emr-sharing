export interface SampleEMRTemplate {
  department: string;
  diagnosisTitle: string;
  content: string;
}

const emrTemplates: SampleEMRTemplate[] = [
  {
    department: '心血管内科',
    diagnosisTitle: '原发性高血压 II 级（高危组）伴窦性心动过速',
    content: [
      '【主诉】反复头晕、胸闷伴活动后心悸 2 周，加重 2 天。',
      '【现病史】患者近 2 周无明显诱因出现头晕、头部胀痛，自测血压最高达 168/104 mmHg，伴轻度胸闷，休息后可部分缓解。无夜间阵发性呼吸困难，无黑朦及晕厥。',
      '【体格与辅助检查】BP 164/102 mmHg，HR 104 次/分，律齐，各瓣膜听诊区未闻及病理性杂音。心电图示：窦性心动过速，左室高电压；血生化示：LDL-C 3.72 mmol/L，空腹血糖 5.4 mmol/L，肾功能正常。',
      '【临床诊断】1. 原发性高血压 II 级（高危组）；2. 窦性心动过速；3. 高低密度脂蛋白血症。',
      '【治疗与处方医嘱】1. 苯磺酸氨氯地平片 5mg 每日1次 口服；2. 琥珀酸美托洛尔缓释片 47.5mg 每日1次 口服；3. 低盐低脂饮食，每日监测晨起及睡前血压，2 周后心内科门诊复查或跨院转诊随访。',
    ].join('\n'),
  },
  {
    department: '呼吸内科',
    diagnosisTitle: '社区获得性肺炎（右肺下叶）伴急性支气管炎',
    content: [
      '【主诉】发热、咳嗽、咳黄痰 4 天，最高体温 38.9℃。',
      '【现病史】患者 4 天前受凉后出现畏寒发热，伴阵发性刺激性咳嗽，咳少量黄脓痰，偶有右侧胸廓牵涉痛，自服退热药后体温反复。',
      '【体格与辅助检查】T 38.4℃，SpO2 96%（未吸氧），右下肺可闻及湿性啰音。血常规：WBC 12.8×10^9/L，NEUT% 83.5%，CRP 46.2 mg/L；胸部高分辨 CT 示：右肺下叶背段斑片状实变影，边缘模糊。',
      '【临床诊断】社区获得性肺炎（右肺下叶，非重症）。',
      '【治疗与处方医嘱】1. 左氧氟沙星片 0.5g 每日1次 口服（疗程 7 天）；2. 氨溴索口服溶液 10ml 每日3次 化痰；3. 多饮水休息，1 周后复查血常规及胸部影像评估吸收情况。',
    ].join('\n'),
  },
  {
    department: '神经内科',
    diagnosisTitle: '偏头痛（无先兆型）伴睡眠障碍',
    content: [
      '【主诉】反复右侧颞部搏动性头痛 3 个月，近 1 周发作频繁。',
      '【现病史】患者近 3 个月劳累或睡眠不足后出现右侧太阳穴搏动样中重度疼痛，持续 4~12 小时，伴恶心、畏光畏声，无肢体麻木无力及言语不清。',
      '【体格与辅助检查】神志清楚，双侧瞳孔等大等圆（3mm），对光反射灵敏，四肢肌力 V 级，病理征阴性。头颅 MRI 平扫 + MRA 未见颅内占位及血管畸形。',
      '【临床诊断】1. 无先兆偏头痛；2. 入睡困难型睡眠障碍。',
      '【治疗与处方医嘱】1. 急性期予以布洛芬缓释胶囊 0.3g 必要时口服；2. 预防性予以盐酸氟桂利嗪胶囊 5mg 每晚1次；3. 规律作息，避免浓茶咖啡刺激。',
    ].join('\n'),
  },
];

let templateCursor = 0;

export const generateSampleEMR = (): SampleEMRTemplate => {
  const tpl = emrTemplates[templateCursor % emrTemplates.length];
  templateCursor += 1;
  return { ...tpl };
};

export const generateRecordID = (): string => {
  const now = new Date();
  const y = now.getFullYear();
  const m = String(now.getMonth() + 1).padStart(2, '0');
  const d = String(now.getDate()).padStart(2, '0');
  const rand = Math.floor(1000 + Math.random() * 9000);
  return `EMR-${y}${m}${d}-${rand}`;
};
