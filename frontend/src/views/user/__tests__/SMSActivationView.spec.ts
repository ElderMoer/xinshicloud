import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import SMSActivationView from '../SMSActivationView.vue'

const { listMock, refreshUserMock, authState, showErrorMock } = vi.hoisted(() => ({
  listMock: vi.fn(),
  refreshUserMock: vi.fn(),
  authState: {
    user: { sms_activation_credits: 2 },
    refreshUser: vi.fn(),
  },
  showErrorMock: vi.fn(),
}))

vi.mock('@/api/smsActivation', () => ({
  smsActivationAPI: {
    list: listMock,
    requestNumber: vi.fn(),
    refreshStatus: vi.fn(),
  },
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authState,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError: showErrorMock,
    showSuccess: vi.fn(),
    showInfo: vi.fn(),
  }),
}))

describe('SMSActivationView layout', () => {
  beforeEach(() => {
    listMock.mockReset()
    refreshUserMock.mockReset()
    showErrorMock.mockReset()
    listMock.mockResolvedValue([])
    refreshUserMock.mockResolvedValue(undefined)
    authState.refreshUser = refreshUserMock
    authState.user = { sms_activation_credits: 2 }
  })

  it('renders inside the standard app layout so the sidebar and header remain visible', async () => {
    const wrapper = mount(SMSActivationView, {
      global: {
        stubs: {
          AppLayout: { template: '<div data-testid="app-layout"><slot /></div>' },
        },
      },
    })

    await flushPromises()

    expect(wrapper.find('[data-testid="app-layout"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('手机接码')
  })
})
