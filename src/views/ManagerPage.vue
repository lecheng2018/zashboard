<template>
  <div
    class="relative h-full overflow-y-auto"
    :style="padding"
  >
    <main class="mx-auto flex max-w-5xl flex-col gap-4 p-3 md:p-6">
      <h1 class="text-xl font-semibold">{{ $t('configManager') }}</h1>
      <p class="text-base-content/70 text-sm">{{ $t('managerIntro') }}</p>
      <p
        v-if="error"
        role="alert"
        class="text-error text-sm break-words"
      >
        {{ error }}
      </p>
      <p
        v-if="message"
        role="status"
        class="text-success text-sm"
      >
        {{ message }}
      </p>
      <p
        v-if="!state && !busy"
        class="text-sm"
      >
        {{ $t('managerUnavailable') }}
      </p>
      <template v-if="state && model">
        <div
          v-if="state.conflict"
          class="border-warning rounded-lg border p-3 text-sm"
        >
          {{ $t('managerConflict') }}
          <button
            class="btn btn-warning btn-sm mt-2"
            :disabled="busy"
            @click="act('import')"
          >
            {{ $t('managerImport') }}
          </button>
        </div>
        <p
          v-if="emptyGroups.length"
          role="alert"
          class="text-warning text-sm break-words"
        >
          {{ $t('managerEmptyGroups', { groups: emptyGroups.join('、') }) }}
        </p>
        <div class="flex flex-wrap gap-2">
          <button
            class="btn btn-sm"
            :disabled="busy"
            @click="load(true)"
          >
            {{ $t('managerRefresh') }}
          </button>
          <button
            class="btn btn-sm"
            :disabled="blocked"
            @click="act('draft')"
          >
            {{ $t('managerSaveDraft') }}
          </button>
          <button
            class="btn btn-primary btn-sm"
            :disabled="blocked"
            @click="act('apply')"
          >
            {{ $t('managerApply') }}
          </button>
          <button
            class="btn btn-sm"
            :disabled="blocked"
            @click="act('preview')"
          >
            {{ $t('managerPreview') }}
          </button>
          <button
            class="btn btn-sm"
            :disabled="blocked || !state.canRollback"
            @click="act('rollback')"
          >
            {{ $t('managerRollback') }}
          </button>
        </div>
        <div class="flex flex-wrap gap-3 text-xs">
          <span v-if="state.dirty">{{ $t('managerDraft') }}</span>
          <span
            v-if="dirty"
            class="text-warning"
            >{{ $t('managerUnsaved') }}</span
          >
          <span
            v-if="busy"
            class="loading loading-spinner loading-xs"
          />
        </div>
        <div
          class="flex flex-wrap gap-2"
          role="tablist"
        >
          <button
            v-for="item in tabs"
            :key="item.key"
            class="btn btn-sm"
            :class="tab === item.key ? 'btn-neutral' : 'btn-ghost'"
            role="tab"
            :aria-selected="tab === item.key"
            @click="tab = item.key"
          >
            {{ $t(item.label) }}
          </button>
        </div>
        <p class="text-base-content/60 text-xs">
          {{ $t('managerOrder') }} {{ $t('managerBaseRules') }}
        </p>
        <section
          v-if="tab === 'providers' || tab === 'groups' || tab === 'ruleProviders'"
          class="flex flex-col gap-2"
          :inert="blocked"
        >
          <button
            class="btn btn-sm self-start"
            :disabled="blocked"
            @click="editObject('')"
          >
            {{ $t('managerAdd') }}
          </button>
          <article
            v-for="[name, item] in objectEntries"
            :key="name"
            class="base-container flex min-w-0 flex-wrap items-center gap-2 p-3"
          >
            <div class="min-w-0 flex-1">
              <div class="font-medium break-words">{{ name }}</div>
              <div class="text-base-content/60 text-xs">
                {{ item.type }}<template v-if="item.behavior"> · {{ item.behavior }}</template>
              </div>
            </div>
            <button
              class="btn btn-sm"
              :disabled="blocked"
              @click="editObject(name)"
            >
              {{ $t('managerEdit') }}
            </button>
            <button
              class="btn btn-ghost btn-sm text-error"
              :disabled="blocked"
              @click="deleteObject(name)"
            >
              {{ $t('delete') }}
            </button>
          </article>
        </section>
        <section
          v-if="tab === 'rules'"
          class="flex flex-col gap-2"
          :inert="blocked"
        >
          <form
            class="base-container grid gap-3 p-3 sm:grid-cols-2"
            @submit.prevent="addRule"
          >
            <label class="flex flex-col gap-1 text-sm"
              >{{ $t('managerType')
              }}<select
                v-model="rule.type"
                class="select w-full"
              >
                <option>DOMAIN-SUFFIX</option>
                <option>DOMAIN</option>
                <option>DOMAIN-KEYWORD</option>
                <option>IP-CIDR</option>
                <option>IP-CIDR6</option>
              </select></label
            >
            <label class="flex flex-col gap-1 text-sm"
              >{{ $t('managerValue')
              }}<input
                v-model="rule.value"
                class="input w-full"
                placeholder="example.com"
                required
            /></label>
            <label class="flex flex-col gap-1 text-sm"
              >{{ $t('managerTarget')
              }}<input
                v-model="rule.target"
                list="manager-targets"
                class="input w-full"
                required
            /></label>
            <button
              class="btn self-end"
              :disabled="blocked"
              type="submit"
            >
              {{ $t(editingRule ? 'submit' : 'managerAdd') }}
            </button>
            <button
              v-if="editingRule"
              class="btn btn-ghost"
              type="button"
              @click="resetRule"
            >
              {{ $t('cancel') }}
            </button>
          </form>
          <article
            v-for="(item, index) in model.rules"
            :key="index"
            class="base-container flex flex-wrap items-center gap-2 p-3"
          >
            <input
              v-model="item.enabled"
              :disabled="blocked"
              type="checkbox"
              class="checkbox checkbox-sm"
              :aria-label="$t('managerEnabled')"
            />
            <div class="min-w-0 flex-1 text-sm break-all">
              {{ item.type }},{{ item.value }} → {{ item.target }}
            </div>
            <button
              class="btn btn-xs"
              :disabled="blocked || index === 0"
              :aria-label="$t('managerUp')"
              @click="move(model.rules, index, -1)"
            >
              ↑
            </button>
            <button
              class="btn btn-xs"
              :disabled="blocked || index === model.rules.length - 1"
              :aria-label="$t('managerDown')"
              @click="move(model.rules, index, 1)"
            >
              ↓
            </button>
            <button
              class="btn btn-ghost btn-xs"
              :disabled="blocked"
              @click="editRule(index)"
            >
              {{ $t('managerEdit') }}
            </button>
            <button
              class="btn btn-ghost btn-xs text-error"
              :disabled="blocked"
              @click="removeItem(model.rules, index)"
            >
              {{ $t('delete') }}
            </button>
          </article>
        </section>
        <section
          v-if="tab === 'categories'"
          class="flex flex-col gap-2"
          :inert="blocked"
        >
          <form
            class="base-container grid gap-3 p-3 sm:grid-cols-2"
            @submit.prevent="addCategory"
          >
            <label class="flex flex-col gap-1 text-sm"
              >{{ $t('managerCategoryName')
              }}<input
                v-model="category.name"
                class="input w-full"
                required
            /></label>
            <label class="flex flex-col gap-1 text-sm"
              >{{ $t('managerRuleProvider')
              }}<select
                v-model="category.provider"
                class="select w-full"
                required
              >
                <option
                  v-for="name in Object.keys(model.ruleProviders)"
                  :key="name"
                >
                  {{ name }}
                </option>
              </select></label
            >
            <label class="flex flex-col gap-1 text-sm"
              >{{ $t('managerTarget')
              }}<input
                v-model="category.target"
                list="manager-targets"
                class="input w-full"
                required
            /></label>
            <button
              class="btn self-end"
              :disabled="blocked"
              type="submit"
            >
              {{ $t(editingCategory ? 'submit' : 'managerAdd') }}
            </button>
            <button
              v-if="editingCategory"
              class="btn btn-ghost"
              type="button"
              @click="resetCategory"
            >
              {{ $t('cancel') }}
            </button>
          </form>
          <article
            v-for="(item, index) in model.categories"
            :key="index"
            class="base-container flex flex-wrap items-center gap-2 p-3"
          >
            <input
              v-model="item.enabled"
              :disabled="blocked"
              type="checkbox"
              class="checkbox checkbox-sm"
              :aria-label="$t('managerEnabled')"
            />
            <div class="min-w-0 flex-1 text-sm">
              <div>{{ item.name }}</div>
              <div class="text-xs break-all">{{ item.provider }} → {{ item.target }}</div>
            </div>
            <button
              class="btn btn-xs"
              :disabled="blocked || index === 0"
              :aria-label="$t('managerUp')"
              @click="move(model.categories, index, -1)"
            >
              ↑
            </button>
            <button
              class="btn btn-xs"
              :disabled="blocked || index === model.categories.length - 1"
              :aria-label="$t('managerDown')"
              @click="move(model.categories, index, 1)"
            >
              ↓
            </button>
            <button
              class="btn btn-ghost btn-xs"
              :disabled="blocked"
              @click="editCategory(index)"
            >
              {{ $t('managerEdit') }}
            </button>
            <button
              class="btn btn-ghost btn-xs text-error"
              :disabled="blocked"
              @click="removeItem(model.categories, index)"
            >
              {{ $t('delete') }}
            </button>
          </article>
        </section>
        <datalist id="manager-targets">
          <option
            v-for="target in targets"
            :key="target"
            :value="target"
          />
        </datalist>
      </template>
      <ManagedObjectEditor
        v-model="editorOpen"
        :kind="editorKind"
        :original-name="editorName"
        :value="editorValue"
        :provider-names="Object.keys(model?.providers || {})"
        :groups="model?.groups || []"
        :save-error="editorError"
        @save="saveObject"
      />
      <DialogWrapper
        v-model="previewOpen"
        :title="$t('managerPreview')"
        box-class="max-w-4xl"
      >
        <p class="text-warning mb-3 text-sm">{{ $t('managerSensitive') }}</p>
        <pre class="max-h-[65dvh] overflow-auto text-xs">{{ preview }}</pre>
      </DialogWrapper>
    </main>
  </div>
</template>

<script setup lang="ts">
import {
  managerAvailable,
  managerRequest,
  type ManagedCategory,
  type ManagedModel,
  type ManagedObject,
  type ManagedRule,
  type ManagerState,
} from '@/api/manager'
import { fetchConfigs } from '@/assembly/config'
import { fetchProxies, proxyMap } from '@/assembly/proxies'
import { fetchRules } from '@/assembly/rules'
import DialogWrapper from '@/components/common/DialogWrapper.vue'
import ManagedObjectEditor from '@/components/manager/ManagedObjectEditor.vue'
import { usePaddingForViews } from '@/composables/use-padding-for-views'
import { activeBackend } from '@/store/setup'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { onBeforeRouteLeave, useRoute } from 'vue-router'

const { t } = useI18n()
const route = useRoute()
const { padding } = usePaddingForViews({ offsetTop: 0, offsetBottom: 16 })
const state = ref<ManagerState>()
const model = ref<ManagedModel>()
const baseline = ref('')
const busy = ref(false)
const error = ref('')
const message = ref('')
const preview = ref('')
const previewOpen = ref(false)
const tab = ref('providers')
const tabs = [
  { key: 'providers', label: 'managerProviders' },
  { key: 'groups', label: 'managerGroups' },
  { key: 'rules', label: 'managerRules' },
  { key: 'categories', label: 'managerCategories' },
  { key: 'ruleProviders', label: 'managerRuleProviders' },
]
const dirty = computed(() => !!model.value && JSON.stringify(model.value) !== baseline.value)
const blocked = computed(() => busy.value || !!state.value?.conflict)
const emptyGroups = computed(() => {
  if (!model.value) return []
  const hasProviders = Object.keys(model.value.providers).length > 0
  return model.value.groups
    .filter((group) => {
      const uses = Array.isArray(group.use) ? group.use : []
      const members = Array.isArray(group.proxies) ? group.proxies : []
      return (
        !uses.some((name) => Object.hasOwn(model.value!.providers, String(name))) &&
        members.length === 0 &&
        group['include-all'] !== true &&
        group['include-all-proxies'] !== true &&
        !(group['include-all-providers'] === true && hasProviders)
      )
    })
    .map((group) => String(group.name))
})
const rule = ref<ManagedRule>({ type: 'DOMAIN-SUFFIX', value: '', target: 'DIRECT', enabled: true })
const category = ref<ManagedCategory>({ name: '', provider: '', target: 'DIRECT', enabled: true })
const editingRule = ref<ManagedRule>()
const editingCategory = ref<ManagedCategory>()
const editorError = ref('')
const targets = computed(() => [
  ...new Set([
    'DIRECT',
    'REJECT',
    'REJECT-DROP',
    'PASS',
    'COMPATIBLE',
    ...Object.entries(proxyMap.value)
      .filter(([name, proxy]) => name !== 'GLOBAL' && !proxy.all && !proxy['provider-name'])
      .map(([name]) => name),
    ...(model.value?.groups.map((item) => String(item.name)) || []),
  ]),
])
const editorOpen = ref(false)
const editorKind = ref<'provider' | 'group' | 'ruleProvider'>('provider')
const editorName = ref('')
const editorValue = ref<ManagedObject>({})
const objectEntries = computed<[string, ManagedObject][]>(() => {
  if (!model.value) return []
  if (tab.value === 'groups') return model.value.groups.map((item) => [String(item.name), item])
  return Object.entries(
    tab.value === 'ruleProviders' ? model.value.ruleProviders : model.value.providers,
  )
})
let generation = 0
const setState = (value: ManagerState) => {
  state.value = value
  model.value = value.model
  baseline.value = JSON.stringify(value.model)
  resetRule()
  resetCategory()
}
const load = async (confirmDiscard = false) => {
  if (confirmDiscard && dirty.value && !window.confirm(t('managerConfirmDiscard'))) return
  const current = ++generation
  busy.value = true
  error.value = ''
  try {
    const value = await managerRequest<ManagerState>('state')
    if (current !== generation) return
    setState(value)
    managerAvailable.value = true
    if (typeof route.query.domain === 'string') {
      rule.value.value = route.query.domain
      tab.value = 'rules'
    }
  } catch (e) {
    if (current === generation) {
      error.value = String(e instanceof Error ? e.message : e)
      managerAvailable.value = false
    }
  } finally {
    if (current === generation) busy.value = false
  }
}
watch(
  activeBackend,
  () => {
    state.value = undefined
    model.value = undefined
    baseline.value = ''
    previewOpen.value = false
    editorOpen.value = false
    preview.value = ''
    message.value = ''
    load()
  },
  { immediate: true },
)
const beforeUnload = (event: BeforeUnloadEvent) => {
  if (dirty.value || busy.value) {
    event.preventDefault()
    event.returnValue = ''
  }
}
window.addEventListener('beforeunload', beforeUnload)
onBeforeUnmount(() => {
  generation++
  window.removeEventListener('beforeunload', beforeUnload)
})
onBeforeRouteLeave(
  () => !busy.value && (!dirty.value || window.confirm(t('managerConfirmDiscard'))),
)

const act = async (action: string) => {
  if (!state.value || !model.value || busy.value) return
  const confirmations: Record<string, string> = {
    apply: 'managerConfirmApply',
    rollback: 'managerConfirmRollback',
    import: 'managerConfirmImport',
  }
  if (confirmations[action] && !window.confirm(t(confirmations[action]))) return
  busy.value = true
  error.value = ''
  message.value = ''
  const current = generation
  try {
    const value = await managerRequest<ManagerState | { yaml: string }>(action, {
      revision: state.value.revision,
      model: model.value,
    })
    if (current !== generation) return
    if ('yaml' in value) {
      preview.value = value.yaml
      previewOpen.value = true
      return
    }
    setState(value)
    if (action === 'draft') message.value = t('managerSaved')
    if (action === 'apply' || action === 'rollback') {
      message.value = t('managerApplied')
      await Promise.all([fetchConfigs(), fetchProxies(), fetchRules()])
    }
  } catch (e) {
    if (current === generation) error.value = e instanceof Error ? e.message : String(e)
  } finally {
    if (current === generation) busy.value = false
  }
}
const editObject = (name: string) => {
  editorKind.value =
    tab.value === 'groups' ? 'group' : tab.value === 'ruleProviders' ? 'ruleProvider' : 'provider'
  editorName.value = name
  editorError.value = ''
  editorValue.value = objectEntries.value.find(([key]) => key === name)?.[1] || {}
  editorOpen.value = true
}
const saveObject = (name: string, value: ManagedObject, groups: string[]) => {
  if (!model.value || blocked.value) return
  const exists = objectEntries.value.some(([key]) => key === name)
  if (!editorName.value && exists) {
    editorError.value = t('managerDuplicate')
    return
  }
  if (editorKind.value === 'group') {
    const index = model.value.groups.findIndex((item) => item.name === editorName.value)
    if (index < 0) model.value.groups.push(value)
    else model.value.groups[index] = value
  } else {
    const key = editorKind.value === 'provider' ? 'providers' : 'ruleProviders'
    model.value[key] = { ...model.value[key], [name]: value }
  }
  if (editorKind.value === 'provider') {
    model.value.groups = model.value.groups.map((group) => {
      if (group['include-all'] === true || group['include-all-providers'] === true) return group
      const uses = Array.isArray(group.use) ? group.use : []
      if (groups.includes(String(group.name)))
        return { ...group, use: uses.includes(name) ? uses : [...uses, name] }
      return uses.includes(name) ? { ...group, use: uses.filter((item) => item !== name) } : group
    })
    message.value = t('managerProviderLinked', { count: groups.length })
  }
  error.value = ''
  editorOpen.value = false
}
const deleteObject = (name: string) => {
  if (!model.value || blocked.value) return
  const provider = tab.value === 'providers'
  const groups = provider
    ? model.value.groups.filter((group) => Array.isArray(group.use) && group.use.includes(name))
    : []
  const confirmation = provider
    ? t('managerDeleteProviderConfirm', {
        name,
        groups: groups.map((group) => String(group.name)).join('、') || t('managerNoGroups'),
      })
    : t('managerDeleteConfirm')
  if (!window.confirm(confirmation)) return
  if (tab.value === 'groups')
    model.value.groups = model.value.groups.filter((item) => item.name !== name)
  else if (provider) {
    delete model.value.providers[name]
    model.value.groups = model.value.groups.map((group) =>
      Array.isArray(group.use) && group.use.includes(name)
        ? { ...group, use: group.use.filter((item) => item !== name) }
        : group,
    )
    message.value = t('managerProviderUnlinked', { count: groups.length })
  } else delete model.value.ruleProviders[name]
  error.value = ''
}
const resetRule = () => {
  editingRule.value = undefined
  rule.value = { type: 'DOMAIN-SUFFIX', value: '', target: 'DIRECT', enabled: true }
}
const resetCategory = () => {
  editingCategory.value = undefined
  category.value = { name: '', provider: '', target: 'DIRECT', enabled: true }
}
const addRule = () => {
  if (!model.value || blocked.value) return
  const value = { ...rule.value, value: rule.value.value.trim() }
  const index = editingRule.value ? model.value.rules.indexOf(editingRule.value) : -1
  if (index < 0) model.value.rules.push(value)
  else model.value.rules[index] = value
  resetRule()
}
const addCategory = () => {
  if (!model.value || blocked.value) return
  const index = editingCategory.value ? model.value.categories.indexOf(editingCategory.value) : -1
  if (index < 0) model.value.categories.push({ ...category.value })
  else model.value.categories[index] = { ...category.value }
  resetCategory()
}
const move = <T,>(items: T[], index: number, delta: number) => {
  const other = index + delta
  if (other < 0 || other >= items.length) return
  const item = items[index]!
  items[index] = items[other]!
  items[other] = item
}
const removeItem = <T,>(items: T[], index: number) => {
  if (window.confirm(t('managerDeleteConfirm'))) {
    const item = items[index]
    if (item === editingRule.value) resetRule()
    if (item === editingCategory.value) resetCategory()
    items.splice(index, 1)
  }
}
const editRule = (index: number) => {
  if (!model.value) return
  editingRule.value = model.value.rules[index]!
  rule.value = { ...editingRule.value }
}
const editCategory = (index: number) => {
  if (!model.value) return
  editingCategory.value = model.value.categories[index]!
  category.value = { ...editingCategory.value }
}
</script>
