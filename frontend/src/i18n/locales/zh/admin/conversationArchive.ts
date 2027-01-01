export default {
  conversationArchive: {
    title: '对话留存',
    description: '查询和查看 API 请求与回复的留存记录',
    filters: {
      email: '用户邮箱',
      emailPlaceholder: '输入用户邮箱',
      model: '模型',
      modelPlaceholder: '输入模型名称',
      from: '开始日期',
      to: '结束日期'
    },
    columns: {
      time: '时间',
      user: '用户',
      model: '模型',
      endpoint: '端点',
      size: '大小',
      actions: '操作'
    },
    actions: {
      refresh: '刷新',
      reset: '重置',
      view: '查看',
      close: '关闭',
      retry: '重试',
      copy: '复制原文',
      copying: '复制中...'
    },
    disabled: {
      title: '对话留存未启用',
      description: '当前服务尚未启用对话留存功能，请启用留存功能后再刷新查看。'
    },
    detail: {
      title: '对话详情',
      loading: '正在加载对话详情...',
      metadata: '基本信息',
      time: '请求时间',
      email: '用户邮箱',
      userId: '用户 ID',
      apiKeyId: 'API 密钥 ID',
      model: '模型',
      endpoint: '请求端点',
      requestId: '请求 ID',
      size: '记录大小',
      status: 'HTTP 状态码',
      duration: '请求耗时',
      stream: '流式请求',
      yes: '是',
      no: '否',
      objectKey: '存储对象路径',
      lineNo: '记录行号',
      request: '请求内容',
      response: '回复内容',
      truncated: '已截断',
      omitted: '已省略',
      rawText: '原始文本',
      emptyContent: '暂无内容',
      responseOmitted: '该条记录的回复内容未被留存。'
    },
    messages: {
      copySuccess: '原文已复制到剪贴板'
    },
    errors: {
      loadFailed: '加载对话留存列表失败，请稍后重试',
      detailFailed: '加载对话详情失败，请稍后重试',
      copyFailed: '复制失败，请检查浏览器剪贴板权限',
      invalidDateRange: '开始日期不能晚于结束日期'
    }
  }
}

