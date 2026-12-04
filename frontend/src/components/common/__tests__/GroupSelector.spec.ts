import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import GroupSelector from '../GroupSelector.vue'

const authState = { isSimpleMode: false }

vi.mock('@/stores', () => ({ useAuthStore: () => authState }))
vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

const groups = [
  { id: 1, name: 'Basic', platform: 'anthropic', status: 'active' },
  { id: 2, name: 'Composite', platform: 'composite', status: 'active' }
] as any

const mountSelector = (modelValue: number[] = [], platform?: string, groupList = groups) => mount(GroupSelector, {
  props: { modelValue, groups: groupList, ...(platform ? { platform } : {}) },
  global: { stubs: { GroupBadge: { props: ['name'], template: '<span>{{ name }}</span>' }, Icon: true } }
})

describe('GroupSelector simple-mode binding policy', () => {
  beforeEach(() => { authState.isSimpleMode = false })

  it('hides composite groups in simple mode and preserves basic groups', () => {
    authState.isSimpleMode = true
    const wrapper = mountSelector()
    expect(wrapper.text()).toContain('Basic')
    expect(wrapper.text()).not.toContain('Composite')
  })

  it('keeps composite groups available in advanced mode', () => {
    const wrapper = mountSelector()
    expect(wrapper.text()).toContain('Composite')
  })

  it('cleans hidden historical composite IDs while preserving visible selections', () => {
    authState.isSimpleMode = true
    const wrapper = mountSelector([1, 2])
    expect(wrapper.emitted('update:modelValue')).toEqual([[[1]]])
  })
})

describe('GroupSelector platform compatibility', () => {
  beforeEach(() => { authState.isSimpleMode = false })

  const platformGroups = [
    { id: 1, name: 'DeepSeek', platform: 'deepseek', status: 'active' },
    { id: 2, name: 'OpenCode', platform: 'opencode_go', status: 'active' },
    { id: 3, name: 'Kimi', platform: 'kimi', status: 'active' },
    { id: 4, name: 'Composite', platform: 'composite', status: 'active' }
  ] as any

  it('lets OpenCode accounts select DeepSeek groups', () => {
    const wrapper = mountSelector([], 'opencode_go', platformGroups)
    expect(wrapper.text()).toContain('DeepSeek')
    expect(wrapper.text()).toContain('OpenCode')
    expect(wrapper.text()).toContain('Composite')
    expect(wrapper.text()).not.toContain('Kimi')
  })

  it('does not let DeepSeek accounts select OpenCode groups', () => {
    const wrapper = mountSelector([], 'deepseek', platformGroups)
    expect(wrapper.text()).toContain('DeepSeek')
    expect(wrapper.text()).not.toContain('OpenCode')
  })
})
