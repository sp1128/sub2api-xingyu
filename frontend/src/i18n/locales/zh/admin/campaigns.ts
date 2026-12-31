export default {
  campaigns: {
    title: '活动管理',
    description: '创建限时活动，查看赠送名额和记录',
    defaultName: '限时注册送额度',
    create: '新建活动',
    edit: '编辑活动',
    saveDraft: '存为草稿',
    start: '开始',
    resume: '恢复',
    pause: '暂停',
    end: '结束',
    viewGrants: '查看赠送记录',
    search: '搜索活动名称...',
    allStatus: '全部状态',
    unlimited: '不限',
    totalGranted: '共送出 ${amount}',
    startsImmediately: '开始后立即生效',
    until: '至 {time}',
    noEnd: '无结束时间',
    created: '草稿已保存，点“开始”后活动才会生效',
    updated: '活动已更新',
    loadFailed: '加载失败，请重试',
    saveFailed: '操作失败，请重试',
    columns: {
      name: '活动',
      status: '状态',
      bonusAmount: '每人赠送',
      granted: '已送 / 名额',
      period: '活动时间',
      actions: '操作'
    },
    types: {
      signup_bonus: '注册送额度'
    },
    statuses: {
      draft: '草稿',
      active: '已开启',
      paused: '已暂停',
      ended: '已结束'
    },
    phases: {
      draft: '草稿',
      scheduled: '未开始',
      running: '进行中',
      sold_out: '名额已满',
      paused: '已暂停',
      ended: '已结束'
    },
    sources: {
      email: '邮箱注册',
      'xingyu-store': '机场账号首次登录',
      google: 'Google',
      github: 'GitHub',
      wechat: '微信',
      dingtalk: '钉钉',
      linuxdo: 'LinuxDo',
      oidc: 'OIDC'
    },
    form: {
      name: '活动名称',
      bonusAmount: '每人赠送金额（美元）',
      maxGrants: '名额',
      budgetHint: '最多送出 ${amount}，填 0 表示不限',
      unlimitedHint: '不限名额，送出总额没有上限',
      startsAt: '开始时间',
      startsAtHint: '留空表示点“开始”后立即生效',
      endsAt: '结束时间',
      endsAtHint: '留空表示一直有效，直到手动结束',
      signupSources: '参与的注册方式',
      sourceRequired: '请至少选择一种注册方式',
      invalidRange: '结束时间必须晚于开始时间',
      maxGrantsPerIP: '同一 IP 最多赠送账号数',
      maxGrantsPerIPHint: '填 0 表示不限。超出的账号照常注册，只是不送。',
      emailDomains: '可获赠的邮箱域名',
      emailDomainsHint: '用逗号或换行分隔，留空表示不限。其他邮箱照常注册，只是不送。',
      showBanner: '在注册页显示活动',
      showBannerHint: '显示赠送金额、剩余名额和截止时间',
      bannerText: '补充说明'
    },
    confirm: {
      active: '开始“{name}”？活动时间内的新用户每人获赠 ${amount}，名额：{quota}。',
      paused: '暂停“{name}”？暂停期间注册的用户不会获赠，之后可以恢复。',
      ended: '结束“{name}”？结束后不能再开启，已送出的额度不受影响。',
      delete: '删除草稿“{name}”？删除后无法恢复。'
    },
    done: {
      active: '活动已开始',
      paused: '活动已暂停',
      ended: '活动已结束',
      delete: '活动已删除'
    },
    grants: {
      title: '赠送记录：{name}',
      search: '搜索邮箱或用户 ID...',
      all: '全部记录',
      granted: '已赠送',
      rejected: '未赠送',
      user: '用户',
      userId: '用户 ID',
      source: '注册方式',
      result: '结果',
      time: '时间',
      manual: '手动补发',
      manualLabel: '给指定用户补发',
      manualGrant: '补发',
      manualHint: '补发不检查活动时间、邮箱域名和 IP，但会占用名额，每人只能领一次。',
      manualDone: '已给 {email} 补发 ${amount}'
    },
    reasons: {
      sold_out: '名额已满',
      email_domain: '邮箱域名不参与',
      duplicate_email: '同一邮箱已领取',
      ip_limit: '同一 IP 超出上限',
      error: '系统错误，可补发'
    },
    errors: {
      CAMPAIGN_NOT_FOUND: '活动不存在，请刷新页面',
      CAMPAIGN_INVALID: '活动设置有误，请检查各项内容',
      CAMPAIGN_INVALID_TRANSITION: '活动状态已变化，请刷新后再试',
      CAMPAIGN_ENDED: '活动已过结束时间或已结束，请先修改结束时间或新建活动',
      CAMPAIGN_NOT_STARTED: '活动还没有开始过，不能补发',
      CAMPAIGN_HAS_RECORDS: '活动已有赠送记录，不能删除',
      CAMPAIGN_SOLD_OUT: '名额已满，请先增加名额',
      CAMPAIGN_ALREADY_GRANTED: '该用户或邮箱已经领取过',
      USER_NOT_FOUND: '找不到该用户'
    }
  }
}
