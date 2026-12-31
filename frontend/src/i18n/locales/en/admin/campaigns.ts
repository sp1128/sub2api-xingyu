export default {
  campaigns: {
    title: 'Campaigns',
    description: 'Create limited-time campaigns and review bonuses granted',
    defaultName: 'Limited-time sign-up bonus',
    create: 'New Campaign',
    edit: 'Edit Campaign',
    saveDraft: 'Save as Draft',
    start: 'Start',
    resume: 'Resume',
    pause: 'Pause',
    end: 'End',
    viewGrants: 'View grant records',
    search: 'Search campaigns...',
    allStatus: 'All statuses',
    unlimited: 'unlimited',
    totalGranted: '${amount} granted in total',
    startsImmediately: 'As soon as started',
    until: 'Until {time}',
    noEnd: 'No end time',
    created: 'Draft saved. The campaign takes effect once you start it.',
    updated: 'Campaign updated',
    loadFailed: 'Failed to load. Please try again.',
    saveFailed: 'Something went wrong. Please try again.',
    columns: {
      name: 'Campaign',
      status: 'Status',
      bonusAmount: 'Bonus per user',
      granted: 'Granted / Quota',
      period: 'Period',
      actions: 'Actions'
    },
    types: {
      signup_bonus: 'Sign-up bonus'
    },
    statuses: {
      draft: 'Draft',
      active: 'Active',
      paused: 'Paused',
      ended: 'Ended'
    },
    phases: {
      draft: 'Draft',
      scheduled: 'Scheduled',
      running: 'Running',
      sold_out: 'Quota reached',
      paused: 'Paused',
      ended: 'Ended'
    },
    sources: {
      email: 'Email sign-up',
      'xingyu-store': 'First login with a store account',
      google: 'Google',
      github: 'GitHub',
      wechat: 'WeChat',
      dingtalk: 'DingTalk',
      linuxdo: 'LinuxDo',
      oidc: 'OIDC'
    },
    form: {
      name: 'Campaign name',
      bonusAmount: 'Bonus per user (USD)',
      maxGrants: 'Quota',
      budgetHint: 'Up to ${amount} in total. Enter 0 for no limit.',
      unlimitedHint: 'No quota, so the total granted has no upper limit',
      startsAt: 'Start time',
      startsAtHint: 'Leave empty to take effect as soon as you start it',
      endsAt: 'End time',
      endsAtHint: 'Leave empty to run until you end it',
      signupSources: 'Eligible sign-up methods',
      sourceRequired: 'Select at least one sign-up method',
      invalidRange: 'The end time must be after the start time',
      maxGrantsPerIP: 'Maximum bonuses per IP',
      maxGrantsPerIPHint: 'Enter 0 for no limit. Accounts over the limit can still sign up without the bonus.',
      emailDomains: 'Eligible email domains',
      emailDomainsHint: 'Separate with commas or new lines. Leave empty for no limit. Other addresses can still sign up without the bonus.',
      showBanner: 'Show on the sign-up page',
      showBannerHint: 'Shows the bonus, remaining quota and end time',
      bannerText: 'Additional text'
    },
    confirm: {
      active: 'Start "{name}"? Each new user during the campaign gets ${amount}. Quota: {quota}.',
      paused: 'Pause "{name}"? Users who sign up while it is paused get no bonus. You can resume it later.',
      ended: 'End "{name}"? It cannot be started again. Bonuses already granted are not affected.',
      delete: 'Delete the draft "{name}"? This cannot be undone.'
    },
    done: {
      active: 'Campaign started',
      paused: 'Campaign paused',
      ended: 'Campaign ended',
      delete: 'Campaign deleted'
    },
    grants: {
      title: 'Grant records: {name}',
      search: 'Search by email or user ID...',
      all: 'All records',
      granted: 'Granted',
      rejected: 'Not granted',
      user: 'User',
      userId: 'User ID',
      source: 'Sign-up method',
      result: 'Result',
      time: 'Time',
      manual: 'Manual',
      manualLabel: 'Grant to a specific user',
      manualGrant: 'Grant',
      manualHint: 'Skips the campaign period, email domain and IP checks, but uses quota. Each user can receive it once.',
      manualDone: 'Granted ${amount} to {email}'
    },
    reasons: {
      sold_out: 'Quota reached',
      email_domain: 'Email domain not eligible',
      duplicate_email: 'Mailbox already received it',
      ip_limit: 'IP limit reached',
      error: 'System error, can be granted manually'
    },
    errors: {
      CAMPAIGN_NOT_FOUND: 'Campaign not found. Refresh the page.',
      CAMPAIGN_INVALID: 'Some campaign settings are invalid. Please check them.',
      CAMPAIGN_INVALID_TRANSITION: 'The campaign status has changed. Refresh and try again.',
      CAMPAIGN_ENDED: 'The campaign has ended. Change the end time or create a new campaign.',
      CAMPAIGN_NOT_STARTED: 'The campaign has never been started, so nothing can be granted yet.',
      CAMPAIGN_HAS_RECORDS: 'A campaign with grant records cannot be deleted',
      CAMPAIGN_SOLD_OUT: 'The quota has been reached. Increase it first.',
      CAMPAIGN_ALREADY_GRANTED: 'This user or mailbox has already received the bonus',
      USER_NOT_FOUND: 'User not found'
    }
  }
}
