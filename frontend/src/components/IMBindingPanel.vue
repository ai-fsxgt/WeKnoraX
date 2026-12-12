<template>
  <div class="im-binding-panel">
    <t-loading :loading="loading" show-overlay>
      <t-tabs v-model="activeTab" class="binding-tabs">
        <t-tab-panel value="create" :label="t('imBinding.createTitle')" :destroy-on-hide="false">
          <section v-if="channels.length" class="binding-list-section">
            <t-alert theme="info" :message="t('imBinding.linkHint')" />
            <div class="binding-list">
              <article v-for="channel in channels" :key="channel.id" class="binding-card">
                <img :src="platformLogo(channel.platform)" :alt="platformLabel(channel.platform)" />
                <div class="binding-card__copy">
                  <div class="binding-card__title">
                    <strong>{{ channel.name || platformLabel(channel.platform) }}</strong>
                    <span class="platform-name">{{ platformLabel(channel.platform) }}</span>
                    <t-tag v-if="channel.binding_mode === 'unified'" size="small" variant="light">
                      {{ t(channel.is_bound ? 'imBinding.unifiedBound' : 'imAdmin.unifiedMode') }}
                    </t-tag>
                  </div>
                  <p>{{ t(channel.allow_group_chat ? 'imAdmin.groupChatEnabled' : 'imAdmin.groupChatDisabled') }}</p>
                </div>
              </article>
            </div>
          </section>

          <section v-else-if="!loading" class="binding-list-section no-channels">
            <t-icon name="chat-message" size="46px" />
            <h3>{{ t('imBinding.noChannelsTitle') }}</h3>
            <p>{{ t('imBinding.noChannels') }}</p>
          </section>
        </t-tab-panel>

        <t-tab-panel
          value="bindings"
          :label="`${t('imBinding.currentBindings')} (${bindings.length})`"
          :destroy-on-hide="false"
        >
          <section class="binding-list-section">
            <div v-if="bindings.length" class="binding-list">
              <article v-for="binding in bindings" :key="binding.id" class="binding-card">
                <img :src="platformLogo(binding.platform)" :alt="platformLabel(binding.platform)" />
                <div class="binding-card__copy">
                  <div class="binding-card__title">
                    <strong>{{ binding.channel_name || platformLabel(binding.platform) }}</strong>
                    <span class="platform-name">{{ platformLabel(binding.platform) }}</span>
                    <t-tag size="small" variant="light">
                      {{ t(binding.binding_scope === 'channel' ? 'imAdmin.unifiedMode' : binding.chat_type === 'group' ? 'imBinding.groupBinding' : 'imBinding.privateBinding') }}
                    </t-tag>
                  </div>
                  <p v-if="binding.binding_scope === 'channel'">{{ t('imBinding.unifiedScope') }}</p>
                  <p v-else>
                    {{ t(binding.chat_type === 'group' ? 'imBinding.groupConversation' : 'imBinding.externalAccount') }}：
                    {{ bindingDisplayName(binding) }}
                  </p>
                  <p>{{ t('imBinding.workspaceLabel') }}：{{ binding.tenant_name }}</p>
                </div>
                <t-button size="small" variant="outline" theme="danger" @click="confirmRevoke(binding)">
                  {{ t('imBinding.revoke') }}
                </t-button>
              </article>
            </div>
            <div v-else-if="!loading" class="empty-bindings">
              <t-icon name="user-clear" size="36px" />
              <p>{{ t('imBinding.noBindings') }}</p>
            </div>
          </section>
        </t-tab-panel>
      </t-tabs>
    </t-loading>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { DialogPlugin, MessagePlugin } from 'tdesign-vue-next'
import { useI18n } from 'vue-i18n'
import {
  deleteIMBinding,
  listBindableIMChannels,
  listIMBindings,
  type BindableIMChannel,
  type IMPlatform,
  type IMUserBinding,
} from '@/api/im'
import wecomLogo from '@/assets/img/im/wecom.svg'
import feishuLogo from '@/assets/img/im/feishu.svg'
import larkLogo from '@/assets/img/im/lark.svg'
import slackLogo from '@/assets/img/im/slack.svg'
import telegramLogo from '@/assets/img/im/telegram.svg'
import dingtalkLogo from '@/assets/img/im/dingtalk.svg'
import wechatLogo from '@/assets/img/im/wechat.svg'
import qqbotLogo from '@/assets/img/im/qqbot.png'

const { t } = useI18n()
const activeTab = ref('create')
const channels = ref<BindableIMChannel[]>([])
const bindings = ref<IMUserBinding[]>([])
const loading = ref(false)

const logoMap: Record<IMPlatform, string> = {
  wecom: wecomLogo,
  feishu: feishuLogo,
  lark: larkLogo,
  slack: slackLogo,
  telegram: telegramLogo,
  dingtalk: dingtalkLogo,
  wechat: wechatLogo,
  qqbot: qqbotLogo,
}

function platformLogo(platform: IMPlatform) {
  return logoMap[platform]
}

function platformLabel(platform: IMPlatform) {
  return t(`agentEditor.im.${platform}`)
}

function bindingDisplayName(binding: IMUserBinding) {
  if (binding.external_user_name) return binding.external_user_name
  if (binding.chat_type === 'direct') return binding.external_user_id
  return binding.external_user_id.slice(-8)
}

async function loadData() {
  loading.value = true
  try {
    const [channelResponse, bindingResponse] = await Promise.all([
      listBindableIMChannels(),
      listIMBindings(),
    ])
    channels.value = channelResponse.data
    bindings.value = bindingResponse.data
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('imBinding.loadFailed'))
  } finally {
    loading.value = false
  }
}

function confirmRevoke(binding: IMUserBinding) {
  const dialog = DialogPlugin.confirm({
    header: t('imBinding.revoke'),
    body: t(binding.binding_scope === 'channel' ? 'imBinding.revokeUnifiedConfirm' : 'imBinding.revokeConfirm', {
      channel: binding.channel_name || platformLabel(binding.platform),
    }),
    confirmBtn: { content: t('imBinding.revoke'), theme: 'danger' },
    cancelBtn: t('common.cancel'),
    onConfirm: async () => {
      dialog.destroy()
      try {
        await deleteIMBinding(binding.id)
        MessagePlugin.success(t('imBinding.revoked'))
        await loadData()
      } catch (error: any) {
        MessagePlugin.error(error?.message || t('imBinding.failed'))
      }
    },
    onCancel: () => dialog.destroy(),
  })
}

onMounted(loadData)
// A binding can be confirmed in another tab or in the IM client.
watch(activeTab, tab => {
  if (tab === 'bindings' && !loading.value) void loadData()
})
</script>

<style scoped lang="less">
.im-binding-panel {
  min-width: 0;
  min-height: 260px;
}

.binding-tabs {
  min-width: 0;

  :deep(.t-tabs__nav-item) {
    font-size: 13px;
  }

  :deep(.t-tabs__content) {
    padding-top: 18px;
  }
}

.binding-list-section {
  min-width: 0;
  padding: 20px;
  border: 1px solid var(--td-component-border);
  border-radius: 10px;
  background: var(--td-bg-color-container);
  box-sizing: border-box;
}

.t-alert + .binding-list {
  margin-top: 16px;
}

.binding-list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 10px;
}

.binding-card {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
  padding: 13px;
  border-radius: 8px;
  background: var(--td-bg-color-secondarycontainer);

  > img {
    width: 34px;
    height: 34px;
    flex-shrink: 0;
    object-fit: contain;
  }

  > button {
    flex-shrink: 0;
    margin-left: auto;
  }
}

.binding-card__copy {
  flex: 1 1 240px;
  min-width: 0;

  p {
    margin: 4px 0 0;
    color: var(--td-text-color-secondary);
    font-size: 12px;
    overflow-wrap: anywhere;
  }
}

.binding-card__title {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;

  strong {
    min-width: 0;
    font-size: 13px;
    overflow-wrap: anywhere;
  }

  .platform-name {
    color: var(--td-text-color-placeholder);
    font-size: 11px;
  }
}

.empty-bindings,
.no-channels {
  padding: 42px 16px;
  color: var(--td-text-color-secondary);
  text-align: center;

  h3 {
    margin: 12px 0 6px;
    color: var(--td-text-color-primary);
  }

  p {
    margin: 8px 0 0;
  }
}

</style>
