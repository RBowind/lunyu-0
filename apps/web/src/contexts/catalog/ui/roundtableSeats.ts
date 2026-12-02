// 首页圆桌卡的示例阵容。群聊阵容由服务端一次定下，接入议题 10 后改为服务端下发并删除本文件。
export const ROUNDTABLE_SEAT_IDS = [3, 4, 1, 6, 15] as const;

// 设计源在空、加载、错误三态固定展示这五席示例肖像；目录还没到时按同一组文件兜底。
export const ROUNDTABLE_DEMO_PORTRAIT_URLS = ROUNDTABLE_SEAT_IDS.map(
  (id) => `assets/portraits/sage-${String(id)}.webp`,
);
