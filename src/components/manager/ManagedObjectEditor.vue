<template>
  <DialogWrapper
    v-model="open"
    :title="$t('managerEdit')"
    box-class="max-w-2xl"
  >
    <form
      class="flex flex-col gap-3 p-2"
      @submit.prevent="save"
    >
      <label class="flex flex-col gap-1 text-sm">
        {{ $t('managerName') }}
        <input
          v-model="name"
          :disabled="!!originalName"
          class="input w-full"
          required
        />
      </label>
      <label class="flex flex-col gap-1 text-sm">
        {{ $t('managerType') }}
        <select
          v-model="type"
          class="select w-full"
        >
          <option
            v-for="item in types"
            :key="item"
            :value="item"
          >
            {{ item }}
          </option>
        </select>
      </label>
      <template v-if="kind !== 'group'">
        <label
          v-if="type === 'http'"
          class="flex flex-col gap-1 text-sm"
        >
          {{ $t('managerURL') }}
          <input
            v-model="url"
            class="input w-full"
            type="url"
            required
            autocomplete="off"
          />
        </label>
        <label
          v-if="type !== 'inline'"
          class="flex flex-col gap-1 text-sm"
        >
          {{ $t('managerPath') }}
          <input
            v-model="path"
            class="input w-full"
          />
        </label>
        <label
          v-if="type === 'http'"
          class="flex flex-col gap-1 text-sm"
        >
          {{ $t('managerInterval') }}
          <input
            v-model.number="interval"
            class="input w-full"
            type="number"
            min="0"
            required
          />
        </label>
      </template>
      <template v-if="kind === 'provider'">
        <fieldset class="flex flex-wrap gap-3 text-sm">
          <legend class="mb-2">{{ $t('managerProviderGroups') }}</legend>
          <p class="text-base-content/60 w-full text-xs">{{ $t('managerProviderGroupsHint') }}</p>
          <label
            v-for="group in groups"
            :key="String(group.name)"
            class="flex items-center gap-2"
          >
            <input
              v-model="selectedGroups"
              :value="String(group.name)"
              :disabled="includesAllProviders(group)"
              type="checkbox"
              class="checkbox checkbox-sm"
            />
            {{ group.name }}
            <span
              v-if="includesAllProviders(group)"
              class="text-base-content/60 text-xs"
            >
              {{ $t('managerAutomaticProviders') }}
            </span>
          </label>
        </fieldset>
        <label class="flex flex-col gap-1 text-sm">
          {{ $t('managerFilter') }}
          <input
            v-model="filter"
            class="input w-full"
          />
        </label>
        <label class="flex items-center gap-2 text-sm">
          <input
            v-model="health"
            type="checkbox"
            class="checkbox checkbox-sm"
          />
          {{ $t('managerHealth') }}
        </label>
      </template>
      <label
        v-if="(kind === 'provider' && health) || (kind === 'group' && type !== 'select')"
        class="flex flex-col gap-1 text-sm"
      >
        {{ $t('managerTestURL') }}
        <input
          v-model="testURL"
          class="input w-full"
          type="url"
          required
        />
      </label>
      <template v-if="kind === 'group'">
        <label class="flex flex-col gap-1 text-sm">
          {{ $t('managerMembers') }}
          <textarea
            v-model="members"
            class="textarea w-full font-mono"
            rows="4"
          />
        </label>
        <fieldset class="flex flex-wrap gap-3 text-sm">
          <legend class="mb-2">{{ $t('managerUses') }}</legend>
          <label
            v-for="provider in availableProviders"
            :key="provider"
            class="flex items-center gap-2"
          >
            <input
              v-model="uses"
              :value="provider"
              type="checkbox"
              class="checkbox checkbox-sm"
            />
            {{ provider }}
            <span
              v-if="!providerNames.includes(provider)"
              class="text-warning text-xs"
            >
              {{ $t('managerMissingProvider') }}
            </span>
          </label>
        </fieldset>
        <label
          v-if="type !== 'select'"
          class="flex flex-col gap-1 text-sm"
        >
          {{ $t('managerInterval') }}
          <input
            v-model.number="interval"
            class="input w-full"
            type="number"
            min="0"
          />
        </label>
      </template>
      <template v-if="kind === 'ruleProvider'">
        <label class="flex flex-col gap-1 text-sm">
          {{ $t('managerBehavior') }}
          <select
            v-model="behavior"
            class="select w-full"
          >
            <option>domain</option>
            <option>ipcidr</option>
            <option>classical</option>
          </select>
        </label>
        <label class="flex flex-col gap-1 text-sm">
          {{ $t('managerFormat') }}
          <select
            v-model="format"
            class="select w-full"
          >
            <option>yaml</option>
            <option>text</option>
            <option>mrs</option>
          </select>
        </label>
      </template>
      <details>
        <summary class="cursor-pointer text-sm">{{ $t('managerAdvanced') }}</summary>
        <textarea
          v-model="advanced"
          class="textarea mt-2 w-full font-mono text-xs"
          rows="8"
        />
      </details>
      <p
        v-if="error || saveError"
        class="text-error text-sm"
        role="alert"
      >
        {{ error || saveError }}
      </p>
      <button
        class="btn btn-primary"
        type="submit"
      >
        {{ $t('submit') }}
      </button>
    </form>
  </DialogWrapper>
</template>

<script setup lang="ts">
import type { ManagedObject } from '@/api/manager'
import DialogWrapper from '@/components/common/DialogWrapper.vue'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{
  kind: 'provider' | 'group' | 'ruleProvider'
  originalName: string
  value: ManagedObject
  providerNames: string[]
  groups: ManagedObject[]
  saveError?: string
}>()
const emit = defineEmits<{
  save: [name: string, value: ManagedObject, groups: string[]]
}>()
const open = defineModel<boolean>()
const { t } = useI18n()
const name = ref('')
const type = ref('http')
const url = ref('')
const path = ref('')
const interval = ref(3600)
const filter = ref('')
const health = ref(true)
const testURL = ref('https://www.gstatic.com/generate_204')
const members = ref('')
const uses = ref<string[]>([])
const selectedGroups = ref<string[]>([])
const availableProviders = computed(() => [...new Set([...props.providerNames, ...uses.value])])
const includesAllProviders = (group: ManagedObject) =>
  group['include-all'] === true || group['include-all-providers'] === true
const behavior = ref('domain')
const format = ref('yaml')
const advanced = ref('{}')
const error = ref('')
const types = computed(() =>
  props.kind === 'group'
    ? [
        'select',
        'url-test',
        'fallback',
        'load-balance',
        ...(props.value.type &&
        !['select', 'url-test', 'fallback', 'load-balance'].includes(String(props.value.type))
          ? [String(props.value.type)]
          : []),
      ]
    : ['http', 'file', 'inline'],
)

watch(open, (value) => {
  if (!value) return
  const item = props.value
  name.value = props.originalName
  type.value = String(item.type || (props.kind === 'group' ? 'select' : 'http'))
  url.value = String(item.url || '')
  path.value = String(item.path || '')
  interval.value = Number(item.interval ?? 3600)
  filter.value = String(item.filter || '')
  const check = (item['health-check'] || {}) as ManagedObject
  health.value = props.originalName ? check.enable === true : true
  testURL.value = String(
    (props.kind === 'provider' ? check.url : item.url) || 'https://www.gstatic.com/generate_204',
  )
  members.value = ((item.proxies || []) as string[]).join('\n')
  uses.value = [...((item.use || []) as string[])]
  selectedGroups.value = props.groups
    .filter((group) => {
      const providers = Array.isArray(group.use) ? group.use : []
      return (
        includesAllProviders(group) ||
        (props.originalName
          ? providers.includes(props.originalName)
          : Array.isArray(group.use) || !Array.isArray(group.proxies) || group.proxies.length === 0)
      )
    })
    .map((group) => String(group.name))
  behavior.value = String(item.behavior || 'domain')
  format.value = String(item.format || 'yaml')
  const extra = { ...item }
  const controlled =
    props.kind === 'group'
      ? ['name', 'type', 'proxies', 'use', 'url', 'interval']
      : props.kind === 'provider'
        ? ['type', 'url', 'path', 'interval', 'filter']
        : ['type', 'url', 'path', 'interval', 'behavior', 'format']
  controlled.forEach((key) => delete extra[key])
  advanced.value = JSON.stringify(extra, null, 2)
  error.value = ''
})

const save = () => {
  try {
    const extra = JSON.parse(advanced.value)
    if (!extra || typeof extra !== 'object' || Array.isArray(extra))
      throw new Error(t('managerBadJSON'))
    const item: ManagedObject = { ...extra, type: type.value }
    if (props.kind === 'group') {
      Object.assign(item, {
        name: name.value.trim(),
        proxies: members.value
          .split('\n')
          .map((v) => v.trim())
          .filter(Boolean),
        use: [...uses.value],
      })
      if (type.value !== 'select')
        Object.assign(item, { url: testURL.value, interval: interval.value })
    } else {
      if (type.value === 'http')
        Object.assign(item, { url: url.value.trim(), interval: interval.value })
      if (path.value.trim()) item.path = path.value.trim()
      if (props.kind === 'provider') {
        if (filter.value) item.filter = filter.value
        item['health-check'] = {
          ...(extra['health-check'] || {}),
          enable: health.value,
          url: testURL.value,
          interval: (extra['health-check'] as ManagedObject | undefined)?.interval ?? 300,
        }
      } else Object.assign(item, { behavior: behavior.value, format: format.value })
    }
    if (!name.value.trim()) throw new Error(t('managerRequired'))
    emit('save', name.value.trim(), item, [...selectedGroups.value])
  } catch (e) {
    error.value = e instanceof Error ? e.message : t('managerBadJSON')
  }
}
</script>
