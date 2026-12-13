export type Locale = "en" | "zh";

export interface ChapterCopy {
  n: string;
  label: string;
  title: string;
  bullets: string[];
  caption: string;
}

export interface Copy {
  hook: { line1: string; line2: string; sub: string; caption: string };
  relay: ChapterCopy;
  upstream: ChapterCopy;
  price: ChapterCopy;
  keys: ChapterCopy;
  topup: ChapterCopy;
  usage: ChapterCopy;
  install: ChapterCopy;
  close: { title: string; sub: string; star: string; caption: string };
  labels: {
    cost: string;
    group: string;
    rate: string;
    sell: string;
    margin: string;
    clients: string;
    providers: string;
    panel: string;
    license: string;
  };
}

export const COPY: Record<Locale, Copy> = {
  en: {
    hook: {
      line1: "Open-source",
      line2: "token relay & resale",
      sub: "OpenAI / Anthropic compatible · bring your own keys · your own sell price",
      caption: "Run your own AI token relay. Open source, and ready to resell.",
    },
    relay: {
      n: "01",
      label: "Relay",
      title: "One endpoint,\nevery client",
      bullets: [
        "OpenAI + Anthropic compatible",
        "Claude Code · Cursor · Codex · SDKs",
        "Streaming, tools, cross-protocol",
      ],
      caption: "Clients only change the base URL.",
    },
    upstream: {
      n: "02",
      label: "Upstream",
      title: "Bring your\nown keys",
      bullets: [
        "OpenAI · Anthropic · Google · DeepSeek …",
        "Key pool, health checks, failover",
        "Upstream keys encrypted at rest",
      ],
      caption: "Pool several providers; traffic fails over when one goes down.",
    },
    price: {
      n: "03",
      label: "Pricing",
      title: "You set the\nsell price",
      bullets: [
        "cost × group × customer rate",
        "Peak / off-peak and cache prices",
        "Raw cost tracked in the model pool",
      ],
      caption: "Model cost × group multiplier × customer rate. Your margin is always visible.",
    },
    keys: {
      n: "04",
      label: "Customers",
      title: "A key for\nevery customer",
      bullets: [
        "Own balance and rate limits",
        "Revoke any time",
        "Claude Code / Cursor config in one click",
      ],
      caption: "Each customer gets a key with its own balance and limits.",
    },
    topup: {
      n: "05",
      label: "Top-up",
      title: "Sell top-up\npacks",
      bullets: [
        "SKUs, orders and fulfilment console",
        "Manual fulfilment out of the box",
        "Online payment channels built in",
      ],
      caption: "Fulfil orders by hand, or switch on a payment channel when ready.",
    },
    usage: {
      n: "06",
      label: "Metering",
      title: "Every token\naccounted for",
      bullets: [
        "Streaming billed exactly once",
        "Per-customer usage and history",
        "Alerts before balances run out",
      ],
      caption: "See who used what, and what it cost.",
    },
    install: {
      n: "07",
      label: "Self-host",
      title: "One command,\nyour server",
      bullets: [
        "Docker + HTTPS set up for you",
        "Offline / intranet bundles",
        "Upgrades with health-gated rollback",
      ],
      caption: "Install on your own server. Offline bundles work inside an intranet, too.",
    },
    close: {
      title: "AI Panel",
      sub: "Open-source token relay & resale",
      star: "Star on GitHub",
      caption: "MIT licensed. Self-host it and start your token business.",
    },
    labels: {
      cost: "Model cost",
      group: "Group ×",
      rate: "Customer rate ×",
      sell: "Sell price",
      margin: "margin",
      clients: "Your clients",
      providers: "Upstream providers",
      panel: "AI Panel",
      license: "MIT · self-hosted",
    },
  },
  zh: {
    hook: {
      line1: "开源",
      line2: "Token 中转与转卖",
      sub: "兼容 OpenAI / Anthropic · 上游密钥自备 · 卖价自己定",
      caption: "自建一个 Token 中转站。开源，随时可以转卖。",
    },
    relay: {
      n: "01",
      label: "中转",
      title: "一个入口\n所有客户端",
      bullets: [
        "兼容 OpenAI + Anthropic",
        "Claude Code · Cursor · Codex · SDK",
        "流式、工具调用、跨协议转换",
      ],
      caption: "客户端只需要换个 Base URL。",
    },
    upstream: {
      n: "02",
      label: "上游",
      title: "上游密钥\n自己带",
      bullets: [
        "OpenAI · Anthropic · Google · DeepSeek …",
        "号池、健康检查、自动切换",
        "上游密钥加密存储",
      ],
      caption: "多个渠道组成号池，某个挂了，流量自动切走。",
    },
    price: {
      n: "03",
      label: "定价",
      title: "卖价\n你说了算",
      bullets: [
        "成本 × 分组倍率 × 客户倍率",
        "高峰 / 低谷与缓存价格",
        "模型池记录原始成本",
      ],
      caption: "模型成本 × 分组倍率 × 客户倍率，利润一目了然。",
    },
    keys: {
      n: "04",
      label: "客户",
      title: "每个客户\n一把密钥",
      bullets: ["独立余额与限速", "随时撤销", "Claude Code / Cursor 配置一键下载"],
      caption: "每个客户一把密钥，独立余额和限速。",
    },
    topup: {
      n: "05",
      label: "充值",
      title: "上架\n充值套餐",
      bullets: ["SKU、订单与发货控制台", "开箱即用的手动发货", "内置在线支付渠道"],
      caption: "订单可以手动发货，准备好再打开在线支付。",
    },
    usage: {
      n: "06",
      label: "计量",
      title: "每个 Token\n都有账",
      bullets: ["流式调用只结算一次", "按客户的用量与历史", "余额不足提前告警"],
      caption: "谁用了什么，花了多少，一眼看清。",
    },
    install: {
      n: "07",
      label: "自建",
      title: "一条命令\n装到你的服务器",
      bullets: ["Docker 与 HTTPS 自动配置", "支持内网离线安装包", "升级带健康检查与自动回滚"],
      caption: "在自己的服务器上一条命令安装，内网离线包也支持。",
    },
    close: {
      title: "AI Panel",
      sub: "开源 Token 中转与转卖平台",
      star: "GitHub 点个 Star",
      caption: "MIT 协议开源。自建部署，开始你的 Token 生意。",
    },
    labels: {
      cost: "模型成本",
      group: "分组倍率 ×",
      rate: "客户倍率 ×",
      sell: "卖价",
      margin: "毛利",
      clients: "你的客户端",
      providers: "上游渠道",
      panel: "AI Panel",
      license: "MIT · 自建部署",
    },
  },
};
