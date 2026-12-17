import i18n from '@/i18n'
export const providerTemplates: Array<{
  name: string
  chat_completions: string
  responses: string
  messages: string
}> = [
  {
    get name() {
      return i18n.t('volcengineArkAgentPlan')
    },
    chat_completions:
      'https://ark.cn-beijing.volces.com/api/plan/v3/chat/completions',
    responses: 'https://ark.cn-beijing.volces.com/api/plan/v3/responses',
    messages: 'https://ark.cn-beijing.volces.com/api/plan/v1/messages',
  },
  {
    get name() {
      return i18n.t('volcengineArkCodingPlan')
    },
    chat_completions:
      'https://ark.cn-beijing.volces.com/api/coding/v3/chat/completions',
    responses: 'https://ark.cn-beijing.volces.com/api/coding/v3/responses',
    messages: 'https://ark.cn-beijing.volces.com/api/coding/v1/messages',
  },
  {
    get name() {
      return i18n.t('tencentCloudTokenhubMainlandChina')
    },
    chat_completions: 'https://tokenhub.tencentmaas.com/v1/chat/completions',
    responses: 'https://tokenhub.tencentmaas.com/v1/responses',
    messages: 'https://tokenhub.tencentmaas.com/v1/messages',
  },
  {
    get name() {
      return i18n.t('tencentCloudTokenhubGlobal')
    },
    chat_completions:
      'https://tokenhub-intl.tencentmaas.com/v1/chat/completions',
    responses: 'https://tokenhub-intl.tencentmaas.com/v1/responses',
    messages: 'https://tokenhub-intl.tencentmaas.com/v1/messages',
  },
  {
    get name() {
      return i18n.t('tencentCloudTokenPlan')
    },
    chat_completions:
      'https://tokenhub.tencentmaas.com/plan/v3/chat/completions',
    responses: 'https://tokenhub.tencentmaas.com/plan/v3/responses',
    messages: 'https://tokenhub.tencentmaas.com/plan/anthropic/v1/messages',
  },
  {
    name: 'DeepSeek',
    chat_completions: 'https://api.deepseek.com/chat/completions',
    responses: 'https://api.deepseek.com/v1/responses',
    messages: 'https://api.deepseek.com/anthropic/v1/messages',
  },
  {
    get name() {
      return i18n.t('alibabaCloudModelStudioPayAs')
    },
    chat_completions:
      'https://{WorkspaceId}.cn-beijing.maas.aliyuncs.com/compatible-mode/v1/chat/completions',
    responses:
      'https://{WorkspaceId}.cn-beijing.maas.aliyuncs.com/compatible-mode/v1/responses',
    messages:
      'https://{WorkspaceId}.cn-beijing.maas.aliyuncs.com/apps/anthropic/v1/messages',
  },
  {
    get name() {
      return i18n.t('alibabaCloudModelStudioTokenPlan')
    },
    chat_completions:
      'https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1/chat/completions',
    responses:
      'https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1/responses',
    messages:
      'https://token-plan.cn-beijing.maas.aliyuncs.com/apps/anthropic/v1/messages',
  },
  {
    get name() {
      return i18n.t('alibabaCloudModelStudioCodingPlan')
    },
    chat_completions:
      'https://coding.dashscope.aliyuncs.com/compatible-mode/v1/chat/completions',
    responses:
      'https://coding.dashscope.aliyuncs.com/compatible-mode/v1/responses',
    messages:
      'https://coding.dashscope.aliyuncs.com/apps/anthropic/v1/messages',
  },
  {
    get name() {
      return i18n.t('qwenAiPayAsYouGo')
    },
    chat_completions:
      'https://maas.qianwenaiapi.com/compatible-mode/v1/chat/completions',
    responses: 'https://maas.qianwenaiapi.com/compatible-mode/v1/responses',
    messages: 'https://maas.qianwenaiapi.com/apps/anthropic/v1/messages',
  },
  {
    get name() {
      return i18n.t('qwenAiTokenPlan')
    },
    chat_completions:
      'https://token-plan.maas.qianwenaiapi.com/compatible-mode/v1/chat/completions',
    responses:
      'https://token-plan.maas.qianwenaiapi.com/compatible-mode/v1/responses',
    messages:
      'https://token-plan.maas.qianwenaiapi.com/apps/anthropic/v1/messages',
  },
  {
    name: 'OpenCode Go',
    chat_completions:
      'https://opencode.ai/inference/go/openai/v1/chat/completions',
    responses: 'https://opencode.ai/inference/go/openai/v1/responses',
    messages: 'https://opencode.ai/inference/go/anthropic/v1/messages',
  },
  {
    name: 'OpenRouter',
    chat_completions: 'https://openrouter.ai/api/v1/chat/completions',
    responses: 'https://openrouter.ai/api/v1/responses',
    messages: 'https://openrouter.ai/api/v1/messages',
  },
  {
    name: 'Groq',
    chat_completions: 'https://api.groq.com/openai/v1/chat/completions',
    responses: 'https://api.groq.com/openai/v1/responses',
    messages: '',
  },
  {
    get name() {
      return i18n.t('siliconflowGlobal')
    },
    chat_completions: 'https://api.siliconflow.com/v1/chat/completions',
    responses: '',
    messages: 'https://api.siliconflow.com/v1/messages',
  },
  {
    get name() {
      return i18n.t('siliconflowChina')
    },
    chat_completions: 'https://api.siliconflow.cn/v1/chat/completions',
    responses: '',
    messages: 'https://api.siliconflow.cn/v1/messages',
  },
  {
    name: 'dots studio',
    chat_completions:
      'https://note3-prev-api.askdiandian.com/v1/chat/completions',
    responses: '',
    messages: 'https://note3-prev-api.askdiandian.com/v1/messages',
  },
  {
    get name() {
      return i18n.t('teamorouterGlobal')
    },
    chat_completions: 'https://api.teamorouter.com/v1/chat/completions',
    responses: 'https://api.teamorouter.com/v1/responses',
    messages: 'https://api.teamorouter.com/v1/messages',
  },
  {
    get name() {
      return i18n.t('teamorouterChina')
    },
    chat_completions: 'https://api.teamorouter.cn/v1/chat/completions',
    responses: 'https://api.teamorouter.cn/v1/responses',
    messages: 'https://api.teamorouter.cn/v1/messages',
  },
  {
    name: 'NVIDIA NIM',
    chat_completions: 'https://integrate.api.nvidia.com/v1/chat/completions',
    responses: 'https://integrate.api.nvidia.com/v1/responses',
    messages: 'https://integrate.api.nvidia.com/v1/messages',
  },
  {
    name: 'EveryAPI',
    chat_completions: 'https://api.everyapi.ai/v1/chat/completions',
    responses: 'https://api.everyapi.ai/v1/responses',
    messages: 'https://api.everyapi.ai/v1/messages',
  },
  {
    name: 'ModelScope',
    chat_completions: 'https://api-inference.modelscope.cn/v1/chat/completions',
    responses: 'https://api-inference.modelscope.cn/v1/responses',
    messages: 'https://api-inference.modelscope.cn/v1/messages',
  },
]
