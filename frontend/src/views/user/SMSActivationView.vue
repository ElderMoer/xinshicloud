<template>
  <AppLayout>
    <div class="space-y-6">
      <div class="rounded-2xl border border-gray-200 bg-white p-6 shadow-sm dark:border-dark-600 dark:bg-dark-800">
      <div class="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
        <div>
          <h1 class="text-2xl font-bold text-gray-900 dark:text-white">手机接码</h1>
          <p class="mt-2 max-w-2xl text-sm leading-relaxed text-gray-600 dark:text-gray-400">
            使用兑换码获得接码次数后，可以向 GrizzlySMS 申请第三方手机号并轮询验证码。超时未收到验证码时，次数会自动退回。
          </p>
        </div>
        <div class="rounded-xl border border-blue-200 bg-blue-50 px-4 py-3 text-blue-900 dark:border-blue-500/30 dark:bg-blue-500/10 dark:text-blue-100">
          <div class="text-xs font-medium uppercase tracking-wide opacity-80">剩余次数</div>
          <div class="mt-1 text-2xl font-bold tabular-nums">{{ remainingCredits }}</div>
        </div>
      </div>
    </div>

    <div class="grid gap-6 lg:grid-cols-[minmax(0,420px),1fr]">
      <section class="rounded-2xl border border-gray-200 bg-white p-6 shadow-sm dark:border-dark-600 dark:bg-dark-800">
        <h2 class="text-lg font-semibold text-gray-900 dark:text-white">申请手机号</h2>
        <p class="mt-1 text-sm text-gray-600 dark:text-gray-400">每次成功获取手机号扣除 1 次。未拿到号码不会扣除次数。</p>

        <form class="mt-6 space-y-4" @submit.prevent="requestNumber">
          <div>
            <label for="sms-service" class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">服务代码</label>
            <input
              id="sms-service"
              v-model.trim="form.service"
              type="text"
              required
              autocomplete="off"
              class="input"
              placeholder="例如：tg、go、wa"
            />
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">填写 GrizzlySMS 支持的 service 代码。</p>
          </div>

          <div>
            <label for="sms-country" class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">国家/地区代码</label>
            <input
              id="sms-country"
              v-model.trim="form.country"
              type="text"
              autocomplete="off"
              class="input"
              placeholder="留空使用后端默认国家"
            />
          </div>

          <div>
            <label for="sms-max-price" class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">最高单价（可选）</label>
            <input
              id="sms-max-price"
              v-model.number="form.max_price"
              type="number"
              min="0"
              step="0.0001"
              class="input"
              placeholder="由后端配置限制上限"
            />
          </div>

          <button
            type="submit"
            :disabled="requesting || remainingCredits <= 0"
            class="btn-primary flex min-h-11 w-full cursor-pointer items-center justify-center gap-2 disabled:cursor-not-allowed disabled:opacity-60"
          >
            <span v-if="requesting" class="h-4 w-4 animate-spin rounded-full border-2 border-white/40 border-t-white"></span>
            {{ requesting ? '申请中...' : '获取手机号' }}
          </button>

          <p v-if="remainingCredits <= 0" class="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-sm text-amber-800 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-100">
            接码次数不足，请先兑换“接码次数”类型兑换码。
          </p>
        </form>
      </section>

      <section class="rounded-2xl border border-gray-200 bg-white shadow-sm dark:border-dark-600 dark:bg-dark-800">
        <div class="flex flex-col gap-3 border-b border-gray-200 p-6 dark:border-dark-600 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <h2 class="text-lg font-semibold text-gray-900 dark:text-white">接码记录</h2>
            <p class="mt-1 text-sm text-gray-600 dark:text-gray-400">点击“刷新验证码”获取最新短信状态。</p>
          </div>
          <button type="button" class="btn-secondary min-h-11 cursor-pointer" :disabled="loading" @click="loadActivations">
            {{ loading ? '刷新中...' : '刷新列表' }}
          </button>
        </div>

        <div v-if="loading && activations.length === 0" class="p-6 text-sm text-gray-500 dark:text-gray-400">正在加载...</div>
        <div v-else-if="activations.length === 0" class="p-6 text-sm text-gray-500 dark:text-gray-400">暂无接码记录。</div>
        <div v-else class="divide-y divide-gray-200 dark:divide-dark-600">
          <article v-for="item in activations" :key="item.id" class="p-6">
            <div class="flex flex-col gap-4 xl:flex-row xl:items-start xl:justify-between">
              <div class="min-w-0 space-y-2">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="rounded-full bg-gray-100 px-2.5 py-1 text-xs font-medium text-gray-700 dark:bg-dark-700 dark:text-gray-200">{{ item.service }}</span>
                  <span :class="statusClass(item.status)" class="rounded-full px-2.5 py-1 text-xs font-medium">{{ statusLabel(item.status, item.credit_refunded) }}</span>
                </div>
                <div class="font-mono text-lg font-semibold text-gray-900 dark:text-white">{{ item.phone_number }}</div>
                <div v-if="item.sms_code" class="rounded-xl border border-green-200 bg-green-50 p-3 dark:border-green-500/30 dark:bg-green-500/10">
                  <div class="text-xs font-medium text-green-700 dark:text-green-200">验证码</div>
                  <div class="mt-1 font-mono text-2xl font-bold tracking-widest text-green-900 dark:text-green-100">{{ item.sms_code }}</div>
                </div>
                <div class="text-xs text-gray-500 dark:text-gray-400">
                  过期时间：{{ formatDate(item.expires_at) }} · 创建时间：{{ formatDate(item.created_at) }}
                </div>
              </div>
              <button
                type="button"
                class="btn-secondary min-h-11 cursor-pointer whitespace-nowrap"
                :disabled="refreshingId === item.id || !canRefresh(item.status)"
                @click="refreshStatus(item.id)"
              >
                {{ refreshingId === item.id ? '刷新中...' : '刷新验证码' }}
              </button>
            </div>
          </article>
        </div>
      </section>
    </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useAuthStore } from '@/stores/auth'
import { smsActivationAPI, type SMSActivation } from '@/api/smsActivation'
import { useAppStore } from '@/stores/app'

const authStore = useAuthStore()
const appStore = useAppStore()

const form = reactive({
  service: '',
  country: '',
  max_price: undefined as number | undefined,
})

const activations = ref<SMSActivation[]>([])
const loading = ref(false)
const requesting = ref(false)
const refreshingId = ref<number | null>(null)

const remainingCredits = computed(() => authStore.user?.sms_activation_credits ?? 0)

async function loadActivations() {
  loading.value = true
  try {
    activations.value = await smsActivationAPI.list(50)
  } catch (error: any) {
    appStore.showError(error?.response?.data?.message || '加载接码记录失败')
  } finally {
    loading.value = false
  }
}

async function requestNumber() {
  requesting.value = true
  try {
    const activation = await smsActivationAPI.requestNumber({
      service: form.service,
      country: form.country || undefined,
      max_price: form.max_price || undefined,
    })
    activations.value = [activation, ...activations.value.filter(item => item.id !== activation.id)]
    await authStore.refreshUser()
    appStore.showSuccess('手机号申请成功')
  } catch (error: any) {
    appStore.showError(error?.response?.data?.message || '申请手机号失败')
  } finally {
    requesting.value = false
  }
}

async function refreshStatus(id: number) {
  refreshingId.value = id
  try {
    const updated = await smsActivationAPI.refreshStatus(id)
    activations.value = activations.value.map(item => (item.id === id ? updated : item))
    if (updated.status === 'received' && updated.sms_code) {
      appStore.showSuccess('验证码已收到')
    } else if (updated.status === 'expired' && updated.credit_refunded) {
      await authStore.refreshUser()
      appStore.showInfo('接码已超时，次数已退回')
    }
  } catch (error: any) {
    appStore.showError(error?.response?.data?.message || '刷新验证码失败')
  } finally {
    refreshingId.value = null
  }
}

function canRefresh(status: string) {
  return status === 'waiting' || status === 'error'
}

function statusLabel(status: string, refunded: boolean) {
  const labels: Record<string, string> = {
    waiting: '等待短信',
    received: '已收到',
    expired: refunded ? '已超时（已退回）' : '已超时',
    canceled: '已取消',
    error: '异常',
  }
  return labels[status] || status
}

function statusClass(status: string) {
  switch (status) {
    case 'received':
      return 'bg-green-100 text-green-700 dark:bg-green-500/15 dark:text-green-200'
    case 'expired':
    case 'canceled':
      return 'bg-gray-100 text-gray-700 dark:bg-dark-700 dark:text-gray-200'
    case 'error':
      return 'bg-red-100 text-red-700 dark:bg-red-500/15 dark:text-red-200'
    default:
      return 'bg-blue-100 text-blue-700 dark:bg-blue-500/15 dark:text-blue-200'
  }
}

function formatDate(value: string) {
  if (!value) return '-'
  return new Date(value).toLocaleString()
}

onMounted(async () => {
  await Promise.all([loadActivations(), authStore.refreshUser()])
})
</script>
