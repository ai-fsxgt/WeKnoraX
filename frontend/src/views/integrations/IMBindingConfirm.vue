<template>
  <main class="binding-page">
    <section class="binding-panel">
      <div v-if="loading" class="state" role="status">
        <t-loading size="large" />
        <p>{{ t('common.loading') }}</p>
      </div>
      <div v-else-if="success" class="state" role="status">
        <t-icon name="check-circle" size="40px" class="success-icon" />
        <h1>{{ t('imBinding.success') }}</h1>
        <p>{{ t('imBinding.returnToChat') }}</p>
      </div>
      <div v-else-if="errorMessage" class="state" role="alert">
        <t-icon name="error-circle" size="40px" class="error-icon" />
        <h1>{{ t('imBinding.title') }}</h1>
        <p>{{ errorMessage }}</p>
      </div>
      <template v-else-if="target">
        <h1>{{ t(unified ? 'imBinding.confirmUnified' : 'imBinding.confirm') }}</h1>
        <dl>
          <dt>{{ t('imBinding.channel') }}</dt>
          <dd>
            {{ target.channel_name }}
            <t-tag size="small" variant="light">{{ t(`agentEditor.im.${target.platform}`) }}</t-tag>
          </dd>
          <dt>{{ t(group ? 'imBinding.groupConversation' : 'imBinding.externalAccount') }}</dt>
          <dd>
            <div v-if="target.external_user_name">{{ target.external_user_name }}</div>
            {{ target.external_user_id }}
          </dd>
          <dt>{{ t('imBinding.authorizer') }}</dt>
          <dd>
            {{ authStore.user?.username }}
            <t-button variant="text" theme="primary" size="small" :disabled="submitting" @click="switchAccount">
              {{ t('imBinding.switchAccount') }}
            </t-button>
          </dd>
        </dl>
        <t-alert
          :theme="unified || group ? 'warning' : 'info'"
          :message="t(unified ? 'imBinding.unifiedNotice' : group ? 'imBinding.groupChatNotice' : 'imBinding.directNotice')"
        />
        <label for="workspace">{{ t('imBinding.workspace') }}</label>
        <t-select
          id="workspace"
          v-model="selectedTenantID"
          :options="workspaceOptions"
          :placeholder="t('imBinding.selectWorkspace')"
          :disabled="submitting"
        />
        <p class="hint">{{ t('imBinding.verifyChat') }}</p>
        <t-button block theme="primary" :loading="submitting" :disabled="!canConfirm" @click="confirm">
          {{ t(unified ? 'imBinding.confirmUnified' : 'imBinding.confirm') }}
        </t-button>
      </template>
    </section>
  </main>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { logout as logoutApi } from '@/api/auth'
import { confirmIMBindingLink, previewIMBindingLink, type IMBindingLink } from '@/api/im'
import { useAuthStore } from '@/stores/auth'
import { markIntegrationOIDCAttempted, rememberIntegrationLoginReturn } from '@/utils/loginReturn'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const { t } = useI18n()
const token = computed(() => new URLSearchParams(route.hash.slice(1)).get('token'))
const target = ref<IMBindingLink | null>(null)
const loading = ref(false)
const submitting = ref(false)
const success = ref(false)
const errorMessage = ref('')
const selectedTenantID = ref<number | null>(null)
const unified = computed(() => target.value?.binding_mode === 'unified')
const group = computed(() => target.value?.chat_type === 'group')
const workspaceOptions = computed(() => authStore.memberships.map(membership => ({
  value: membership.tenant_id,
  label: membership.tenant_name || String(membership.tenant_id),
})))
const canConfirm = computed(() => !loading.value && !submitting.value && !success.value && !errorMessage.value
  && workspaceOptions.value.some(option => option.value === selectedTenantID.value))

function bindingError(error: { message?: string }) {
  switch (error.message) {
    case 'binding_link_invalid': return t('imBinding.expired')
    case 'channel_already_bound': return t('imBinding.unifiedAlreadyBound')
    case 'conversation_already_bound': return t('imBinding.alreadyBound')
    case 'private_account_already_bound': return t('imBinding.privateAlreadyBound')
    case 'binding_unavailable': return t('imBinding.unavailable')
    case 'binding_membership_invalid': return t('imBinding.membershipInvalid')
    case 'binding_failed': return t('imBinding.failed')
    default: return error.message || t('imBinding.failed')
  }
}

function refreshBindingAccount() {
  // Another tab changed the login. Refreshing the user triggers a fresh preview, never a submission.
  target.value = null
  selectedTenantID.value = null
  submitting.value = false
  errorMessage.value = t('imBinding.accountChanged')
  void authStore.refreshFromAuthMe()
}

watch([token, () => authStore.currentUserId], async ([linkToken, userID], _, onCleanup) => {
  // 切换账号退出后不再预览，避免未登录请求触发全局登录跳转
  if (!userID) return
  let active = true
  onCleanup(() => { active = false })
  target.value = null
  selectedTenantID.value = null
  success.value = false
  submitting.value = false
  loading.value = Boolean(linkToken)
  errorMessage.value = ''
  if (!linkToken) {
    errorMessage.value = t('imBinding.expired')
    return
  }
  try {
    const response = await previewIMBindingLink(linkToken)
    if (!active) return
    if (response.data.user_id !== userID) {
      refreshBindingAccount()
      return
    }
    target.value = response.data
  } catch (error: any) {
    if (active) errorMessage.value = bindingError(error)
  } finally {
    if (active) loading.value = false
  }
}, { immediate: true })

async function switchAccount() {
  await logoutApi()
  authStore.logout()
  rememberIntegrationLoginReturn(route.fullPath)
  // 不自动跳转单点登录，否则会用原会话登回同一账号
  markIntegrationOIDCAttempted()
  await router.replace('/login')
}

async function confirm() {
  const current = target.value
  if (!current || !canConfirm.value || !token.value || selectedTenantID.value === null) return
  submitting.value = true
  try {
    await confirmIMBindingLink(token.value, selectedTenantID.value, current.user_id)
    if (target.value === current) success.value = true
  } catch (error: any) {
    if (target.value !== current) return
    if (error.message === 'binding_account_changed') {
      refreshBindingAccount()
      return
    }
    errorMessage.value = bindingError(error)
  } finally {
    if (target.value === current) submitting.value = false
  }
}
</script>

<style scoped lang="less">
.binding-page {
  min-height: 100dvh;
  box-sizing: border-box;
  display: grid;
  place-items: center;
  padding: 20px;
  background: var(--td-bg-color-page);
  color: var(--td-text-color-primary);
}

.binding-panel {
  width: min(100%, 460px);
  min-width: 0;
  padding: clamp(20px, 5vw, 32px);
  border-radius: 16px;
  box-sizing: border-box;
  background: var(--td-bg-color-container);
  box-shadow: var(--td-shadow-1);
  overflow-wrap: anywhere;

  h1 {
    margin: 0;
    font-size: 22px;
    line-height: 1.4;
  }

  dl {
    display: grid;
    grid-template-columns: fit-content(40%) 1fr;
    gap: 12px 18px;
    margin: 22px 0;
    font-size: 14px;
  }

  dd {
    margin: 0;
    text-align: right;
  }

  dt, p {
    color: var(--td-text-color-secondary);
  }

  label {
    display: block;
    margin: 22px 0 8px;
    font-weight: 500;
  }

  .hint {
    margin: 12px 0 20px;
    font-size: 13px;
    line-height: 1.6;
  }
}

.state {
  display: grid;
  justify-items: center;
  gap: 14px;
  text-align: center;

  p { margin: 0; }
  .success-icon { color: var(--td-success-color); }
  .error-icon { color: var(--td-error-color); }
}
</style>
