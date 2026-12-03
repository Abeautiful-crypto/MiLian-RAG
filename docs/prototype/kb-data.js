/* 米连科技 · 共享知识库数据（三端共用）
   管理端写入 → 员工手册端 / 客服端读取
   关键字段 scope：public 客户可见 / staff 仅员工 / confidential 仅指定部门 */
window.ML = {
  key: 'milianKB_v2',
  scopeLabel: { public: '公开', staff: '内部', confidential: '机密' },
  scopeDesc: {
    public: '客户与员工均可检索，客服端默认只能查这一层',
    staff: '仅登录员工可检索，客服端永远看不到',
    confidential: '仅指定部门可检索，越权访问直接拒绝'
  },
  seed: function () {
    return {
      entries: [
        /* ================= 客服知识库（公开，客户可问） ================= */
        { id: 'S01', kb: 'service', cat: '账号与登录', title: '如何修改绑定手机号', chapter: '', ver: 'v1.8', date: '2026-11-20', scope: 'public', dept: 'all', type: '', author: '', status: '已入库',
          content: '进入「我的 - 设置 - 账号与安全 - 手机号」，点击更换，验证原手机号后输入新号码并接收验证码即可完成。原手机号已停用的，可通过实名认证信息申诉更换，需上传身份证正反面，审核 1-3 个工作日。' },
        { id: 'S02', kb: 'service', cat: '会员与付费', title: '会员权益与自动续费', chapter: '', ver: 'v1.6', date: '2026-11-15', scope: 'public', dept: 'all', type: '', author: '', status: '已入库',
          content: '会员开通后可享受无限次视频相亲、查看访客记录、优先推荐等权益。自动续费可在「我的 - 会员中心 - 管理自动续费」中关闭，关闭后当期权益不受影响，到期不再扣费。如需退款请参考充值退款规则。' },
        { id: 'S03', kb: 'service', cat: '充值退款', title: '充值退款规则', chapter: '', ver: 'v2.0', date: '2026-11-18', scope: 'public', dept: 'all', type: '', author: '', status: '已入库',
          content: '未消费的虚拟币可在充值后 7 天内申请退款，已消费部分不予退还。退款路径：「我的 - 钱包 - 交易记录 - 申请退款」，审核通过后 3-7 个工作日原路退回。通过苹果 App 内购的订单需走 Apple 官方退款渠道。' },
        { id: 'S04', kb: 'service', cat: '实名认证', title: '实名认证流程', chapter: '', ver: 'v1.5', date: '2026-10-28', scope: 'public', dept: 'all', type: '', author: '', status: '已入库',
          content: '为符合监管要求，聊天与视频功能需完成实名认证。路径：「我的 - 设置 - 实名认证」，上传身份证正反面并完成人脸识别，通常 5 分钟内审核通过。认证信息仅用于身份核验，不会对其他人展示。' },
        { id: 'S05', kb: 'service', cat: '账号安全', title: '账号被封禁如何申诉', chapter: '', ver: 'v1.3', date: '2026-10-12', scope: 'public', dept: 'all', type: '', author: '', status: '已入库',
          content: '账号因违规被限制的，可在登录页点击「申诉」提交材料，或发送邮件至 support@milian.com。申诉需提供注册手机号与身份信息，审核周期 3 个工作日。涉及诈骗、色情等严重违规的，不予解封。' },
        { id: 'S06', kb: 'service', cat: '隐私与安全', title: '隐私政策与信息保护', chapter: '', ver: 'v2.1', date: '2026-11-22', scope: 'public', dept: 'all', type: '', author: '', status: '已入库',
          content: '我们仅在提供服务所必需的范围内收集信息，包括手机号、设备信息、位置（用于同城推荐）。未经同意不会向第三方提供个人信息。可在「我的 - 设置 - 隐私」中查看并管理授权，也可申请导出或删除个人数据。' },

        /* ================= 员工手册（内部，仅员工可查） ================= */
        { id: 'H01', kb: 'handbook', cat: '假期管理', title: '年假申请与使用规则', chapter: '第 4 章 假期管理 · 第 12 条', ver: 'v3.2', date: '2026-11-18', scope: 'staff', dept: 'all', type: '', author: '', status: '已入库',
          content: '入职满 1 年享 5 天年假，满 5 年享 10 天，满 10 年享 15 天。需在 OA「请假」模块提前 3 个工作日提交，经直属主管审批后生效。当年未休完可顺延至次年 3 月 31 日，逾期作废。' },
        { id: 'H02', kb: 'handbook', cat: '假期管理', title: '病假与事假规定', chapter: '第 4 章 假期管理 · 第 15 条', ver: 'v3.2', date: '2026-11-18', scope: 'staff', dept: 'all', type: '', author: '', status: '已入库',
          content: '病假需提供二级以上医院出具的病假证明，连续 3 天以上须提交诊断书原件。事假按日扣发当日工资，全年累计不超过 10 天，超出部分按旷工处理。' },
        { id: 'H03', kb: 'handbook', cat: '假期管理', title: '婚假、产假与陪产假', chapter: '第 4 章 假期管理 · 第 18 条', ver: 'v3.2', date: '2026-11-18', scope: 'staff', dept: 'all', type: '', author: '', status: '已入库',
          content: '婚假 10 天（含法定 3 天），需在领证后 1 年内使用。产假按当地政策执行，公司额外提供 30 天带薪育儿假。陪产假 15 天，需在配偶生产后 3 个月内休完。' },
        { id: 'H05', kb: 'handbook', cat: '薪酬福利', title: '五险一金缴纳规则', chapter: '第 5 章 薪酬福利 · 第 22 条', ver: 'v3.2', date: '2026-11-10', scope: 'staff', dept: 'all', type: '', author: '', status: '已入库',
          content: '入职当月 15 日前入职的，当月起缴纳五险一金；15 日后入职的，次月起缴纳。缴纳基数为上年度月平均工资，每年 7 月按当地社保局公布口径调整。' },
        { id: 'H06', kb: 'handbook', cat: '薪酬福利', title: '年度体检与补充商业保险', chapter: '第 5 章 薪酬福利 · 第 26 条', ver: 'v3.1', date: '2026-09-05', scope: 'staff', dept: 'all', type: '', author: '', status: '已入库',
          content: '每年 9 月统一组织体检，可在人事系统选择套餐并预约，费用由公司承担。转正后自动加入补充商业保险，覆盖门诊、住院及意外，配偶子女可按优惠价加保。' },
        { id: 'H07', kb: 'handbook', cat: '人事流程', title: '新员工入职指南', chapter: '第 2 章 人事流程 · 第 3 条', ver: 'v3.2', date: '2026-11-01', scope: 'staff', dept: 'all', type: '', author: '', status: '已入库',
          content: '入职当天需携带身份证、学历证书、离职证明原件到人事部办理。当天完成工牌领取、账号开通、社保登记。入职 3 日内完成新人培训与信息安全考试。' },
        { id: 'H08', kb: 'handbook', cat: '人事流程', title: '试用期转正流程', chapter: '第 2 章 人事流程 · 第 6 条', ver: 'v3.2', date: '2026-11-01', scope: 'staff', dept: 'all', type: '', author: '', status: '已入库',
          content: '试用期 3 个月，最长不超过 6 个月。试用期第 2 个月末由直属主管发起转正评估，员工在 OA 提交转正申请与工作总结，经主管、部门负责人、人事三级审批后生效。' },
        { id: 'H09', kb: 'handbook', cat: '人事流程', title: '离职手续办理', chapter: '第 2 章 人事流程 · 第 9 条', ver: 'v3.2', date: '2026-11-01', scope: 'staff', dept: 'all', type: '', author: '', status: '已入库',
          content: '正式员工需提前 30 天提交书面离职申请，试用期提前 3 天。离职前完成工作交接、资产归还、权限回收，人事在最后一个工作日出具离职证明并办理社保减员。' },
        { id: 'H10', kb: 'handbook', cat: '公司制度', title: '考勤与打卡规则', chapter: '第 3 章 公司制度 · 第 10 条', ver: 'v3.2', date: '2026-10-20', scope: 'staff', dept: 'all', type: '', author: '', status: '已入库',
          content: '工作时间 9:30–18:30，弹性上下班各 1 小时。每日需在办公区或远程打卡，漏打卡当月可补卡 3 次，超出按迟到处理。连续旷工 3 天视为自动离职。' },
        { id: 'H11', kb: 'handbook', cat: '公司制度', title: '信息安全与数据保密', chapter: '第 3 章 公司制度 · 第 11 条', ver: 'v3.2', date: '2026-10-20', scope: 'staff', dept: 'all', type: '', author: '', status: '已入库',
          content: '禁止将客户数据、源代码、内部文档上传至外部网盘或公开大模型。敏感数据外发需走审批并加密。违反者按情节轻重给予警告至解除劳动合同处理。' },
        { id: 'H12', kb: 'handbook', cat: 'IT 支持', title: 'VPN 与账号权限申请', chapter: '第 6 章 IT 支持 · 第 30 条', ver: 'v3.0', date: '2026-08-15', scope: 'staff', dept: 'all', type: '', author: '', status: '已入库',
          content: '在 IT 服务台提交「VPN 开通」工单，需主管审批，1 个工作日内开通。生产环境权限需部门负责人与安全组双审批，权限每季度复核一次。' },
        { id: 'H14', kb: 'handbook', cat: '行政服务', title: '工牌补办与门禁权限', chapter: '第 7 章 行政服务 · 第 35 条', ver: 'v3.1', date: '2026-09-20', scope: 'staff', dept: 'all', type: '', author: '', status: '已入库',
          content: '工牌遗失需在 OA 提交补办申请，工本费 30 元从当月工资扣除，3 个工作日制卡完成。门禁权限按部门区域默认开通，跨区域需行政审批。' },
        { id: 'H15', kb: 'handbook', cat: '行政服务', title: '出差与费用报销标准', chapter: '第 7 章 行政服务 · 第 38 条', ver: 'v3.2', date: '2026-11-05', scope: 'staff', dept: 'all', type: '', author: '', status: '已入库',
          content: '出差需提前在 OA 提交出差申请并审批。住宿标准：一线城市 500 元/晚，二线 400 元/晚，其他 300 元/晚。交通优先高铁二等座，市内交通实报实销，发票需在出差结束后 15 日内提交。' },
        { id: 'H16', kb: 'handbook', cat: '培训发展', title: '新人培训与导师制', chapter: '第 8 章 培训发展 · 第 40 条', ver: 'v3.1', date: '2026-09-01', scope: 'staff', dept: 'all', type: '', author: '', status: '已入库',
          content: '入职首月参加为期 3 天的新人训练营，内容含公司介绍、业务概览、信息安全、研发规范。每位新人配备一名导师，为期 3 个月，每周至少 1 次一对一沟通。' },

        /* ================= 工作资料（内部 / 机密，仅员工可查） ================= */
        { id: 'W01', kb: 'work', cat: '工作报告', title: '技术中心 2026 年 11 月第 4 周周报', chapter: '', ver: 'v1', date: '2026-11-28', scope: 'staff', dept: 'all', type: '周报', author: '陈春博', status: '已入库',
          content: '本周完成：\n1. RAG 检索链路优化，召回由纯向量改为向量 + 关键词混合，重排模型替换为 bge-reranker，人工抽检 50 条问答准确率由 82% 提升至 91%。\n2. 完成员工手册场景的 collection 拆分，公共制度内容单独建库避免重复存储。\n下周计划：接入工作资料类文档，补充按部门过滤的权限逻辑。\n风险：向量库单节点内存接近 80%，需评估扩容时间点。' },
        { id: 'W02', kb: 'work', cat: '工作报告', title: '技术中心 2026 年 11 月第 3 周周报', chapter: '', ver: 'v1', date: '2026-11-21', scope: 'staff', dept: 'all', type: '周报', author: '陈春博', status: '已入库',
          content: '本周完成：\n1. 智能客服与员工手册双场景 collection 拆分上线。\n2. 修复合同到期提醒任务重复推送问题，根因是定时任务未加分布式锁，已改为 Redis 锁 + 幂等校验。\n3. 补充 120 条回归用例，覆盖 6 类常见问法。' },
        { id: 'W03', kb: 'work', cat: '工作报告', title: '技术中心 2026 年 11 月第 2 周周报', chapter: '', ver: 'v1', date: '2026-11-14', scope: 'staff', dept: 'all', type: '周报', author: '陈春博', status: '已入库',
          content: '本周完成：\n1. 文档切片策略由固定 500 字改为按段落语义切分，回答完整度明显改善。\n2. 完成重排批量推理改造，单次检索耗时下降约 35%。' },
        { id: 'W04', kb: 'work', cat: '工作报告', title: '技术中心 2026 年 10 月月度经营数据', chapter: '', ver: 'v1', date: '2026-11-03', scope: 'confidential', dept: '管理层', type: '月报', author: '技术中心', status: '已入库',
          content: '10 月 RAG 知识库一期上线，覆盖智能客服场景，人工客服配置由 30 人降至 5 人。系统日均问答量 4200 次，自动解决率 78%，平均响应时间 1.8 秒。下阶段重点：员工手册场景接入、多轮对话上下文优化、向量库容量扩容评估。' },
        { id: 'W05', kb: 'work', cat: '项目文档', title: 'RAG 知识库技术方案', chapter: '', ver: 'v2.3', date: '2026-10-15', scope: 'staff', dept: 'all', type: '项目文档', author: '陈春博', status: '已入库',
          content: '系统分离线与在线两条链路。\n离线侧：文档解析（支持 PDF / Word / 图片 OCR）→ 按语义切片 → Embedding 向量化 → 写入向量库。\n在线侧：问题向量化 → 向量召回 Top20 → Cross-Encoder 重排 Top3 → Prompt 拼装 → 大模型流式生成。\n向量库按业务分 collection，公共内容单独存放以避免重复存储；不同 collection 必须使用同一 Embedding 模型，否则向量不可比。' },
        { id: 'W06', kb: 'work', cat: '项目文档', title: 'ADX 竞价模块改造设计', chapter: '', ver: 'v1.4', date: '2026-08-20', scope: 'staff', dept: 'all', type: '项目文档', author: '陈春博', status: '已入库',
          content: '竞价链路：媒体 SDK 请求 → 定向过滤 → 底价过滤 → eCPM 比价 → 创意回传。合约流量按保量锁定优先占用，剩余流量才进入竞价池。改造重点是将同步比价改为异步预计算，P99 延迟由 180ms 降至 95ms。' },
        { id: 'W07', kb: 'work', cat: '会议纪要', title: 'Q4 技术规划会纪要', chapter: '', ver: 'v1', date: '2026-10-08', scope: 'staff', dept: 'all', type: '会议纪要', author: '技术中心', status: '已入库',
          content: '议题：Q4 重点方向。\n决议：\n1. RAG 知识库由智能客服扩展至员工手册与内部工作资料场景。\n2. 建立知识库权限分级（公开 / 内部 / 机密），客服端仅可检索公开内容。\n3. 12 月前完成向量库容量评估与扩容方案。' },
        { id: 'W08', kb: 'work', cat: '会议纪要', title: '知识库权限评审会纪要', chapter: '', ver: 'v1', date: '2026-11-25', scope: 'staff', dept: 'all', type: '会议纪要', author: '技术中心', status: '已入库',
          content: '明确三级可见范围：公开（客户与员工均可检索）、内部（仅登录员工）、机密（仅指定部门）。\n确定客服端检索请求强制携带 scope=public 过滤条件，且由服务端注入，不接受前端传参，防止越权。\n工作资料类文档按部门归属打标，跨部门访问需审批。' }
      ],
      logs: []
    };
  },
  load: function () {
    try {
      var raw = localStorage.getItem(this.key);
      if (raw) { var d = JSON.parse(raw); if (d && d.entries) return d; }
    } catch (e) {}
    var s = this.seed();
    try { localStorage.setItem(this.key, JSON.stringify(s)); } catch (e) {}
    return s;
  },
  save: function (st) {
    try { localStorage.setItem(this.key, JSON.stringify(st)); } catch (e) {}
  },
  reset: function () {
    var s = this.seed();
    this.save(s);
    return s;
  }
};
