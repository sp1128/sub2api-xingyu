export default {
  conversationArchive: {
    title: 'Conversation Archive',
    description: 'Search and inspect archived API requests and responses',
    filters: {
      email: 'User Email',
      emailPlaceholder: 'Enter user email',
      model: 'Model',
      modelPlaceholder: 'Enter model name',
      from: 'Start Date',
      to: 'End Date'
    },
    columns: {
      time: 'Time',
      user: 'User',
      model: 'Model',
      endpoint: 'Endpoint',
      size: 'Size',
      actions: 'Actions'
    },
    actions: {
      refresh: 'Refresh',
      reset: 'Reset',
      view: 'View',
      close: 'Close',
      retry: 'Retry',
      copy: 'Copy Raw',
      copying: 'Copying...'
    },
    disabled: {
      title: 'Conversation Archiving Is Disabled',
      description: 'Conversation archiving is not enabled on this server. Enable it and refresh the page to view archived records.'
    },
    detail: {
      title: 'Conversation Details',
      loading: 'Loading conversation details...',
      metadata: 'Metadata',
      time: 'Request Time',
      email: 'User Email',
      userId: 'User ID',
      apiKeyId: 'API Key ID',
      model: 'Model',
      endpoint: 'Endpoint',
      requestId: 'Request ID',
      size: 'Record Size',
      status: 'HTTP Status',
      duration: 'Duration',
      stream: 'Streaming',
      yes: 'Yes',
      no: 'No',
      objectKey: 'Storage Object Key',
      lineNo: 'Line Number',
      request: 'Request',
      response: 'Response',
      truncated: 'Truncated',
      omitted: 'Omitted',
      rawText: 'Raw Text',
      emptyContent: 'No content available',
      responseOmitted: 'The response content was not retained for this record.'
    },
    messages: {
      copySuccess: 'Raw content copied to clipboard'
    },
    errors: {
      loadFailed: 'Failed to load the conversation archive. Please try again later.',
      detailFailed: 'Failed to load conversation details. Please try again later.',
      copyFailed: 'Failed to copy. Please check your browser clipboard permissions.',
      invalidDateRange: 'The start date cannot be later than the end date.'
    }
  }
}

