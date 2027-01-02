<script setup lang="ts">
export type IconName =
  | 'sun'
  | 'moon'
  | 'plus'
  | 'close'
  | 'check'
  | 'copy'
  | 'chevron-right'
  | 'chevron-down'
  | 'arrow-left'
  | 'search'
  | 'sort-asc'
  | 'sort-desc'
  | 'user'
  | 'key'
  | 'logout'
  | 'trash'
  | 'reset'
  | 'alert'
  | 'terminal'
  | 'server'
  | 'box'

withDefaults(defineProps<{ name: IconName; size?: number }>(), { size: 15 })
</script>

<template>
  <svg
    class="icon"
    :width="size"
    :height="size"
    viewBox="0 0 16 16"
    fill="none"
    stroke="currentColor"
    stroke-width="1.5"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <template v-if="name === 'sun'">
      <circle cx="8" cy="8" r="3" />
      <path d="M8 1.5V3M8 13V14.5M1.5 8H3M13 8H14.5M3.4 3.4L4.5 4.5M11.5 11.5L12.6 12.6M12.6 3.4L11.5 4.5M4.5 11.5L3.4 12.6" />
    </template>
    <template v-else-if="name === 'moon'">
      <path d="M13.2 9.8A5.5 5.5 0 0 1 6.2 2.8a5.5 5.5 0 1 0 7 7Z" />
    </template>
    <template v-else-if="name === 'plus'">
      <path d="M8 3.2V12.8M3.2 8H12.8" />
    </template>
    <template v-else-if="name === 'close'">
      <path d="M4 4L12 12M12 4L4 12" />
    </template>
    <template v-else-if="name === 'check'">
      <path d="M3.2 8.4L6.4 11.6L12.8 4.4" />
    </template>
    <template v-else-if="name === 'copy'">
      <rect x="5.5" y="5.5" width="8" height="8" rx="1.5" />
      <path d="M10.5 5.5V3.5a1 1 0 0 0-1-1h-6a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h2" />
    </template>
    <template v-else-if="name === 'chevron-right'">
      <path d="M6 3.5L10.5 8L6 12.5" />
    </template>
    <template v-else-if="name === 'chevron-down'">
      <path d="M3.5 6L8 10.5L12.5 6" />
    </template>
    <template v-else-if="name === 'arrow-left'">
      <path d="M13 8H3.5M7 4L3 8L7 12" />
    </template>
    <template v-else-if="name === 'search'">
      <circle cx="7" cy="7" r="4.5" />
      <path d="M10.4 10.4L13.8 13.8" />
    </template>
    <template v-else-if="name === 'sort-asc'">
      <path d="M4.5 9.5L8 6L11.5 9.5" />
    </template>
    <template v-else-if="name === 'sort-desc'">
      <path d="M4.5 6.5L8 10L11.5 6.5" />
    </template>
    <template v-else-if="name === 'user'">
      <circle cx="8" cy="5.2" r="2.7" />
      <path d="M3 13.5c.8-2.4 2.6-3.5 5-3.5s4.2 1.1 5 3.5" />
    </template>
    <template v-else-if="name === 'key'">
      <circle cx="5.5" cy="8" r="2.8" />
      <path d="M8.3 8H14M11.8 8V10.2M13.8 8V9.6" />
    </template>
    <template v-else-if="name === 'logout'">
      <path d="M6 2.5H3.5a1 1 0 0 0-1 1v9a1 1 0 0 0 1 1H6M10.5 5L13.5 8L10.5 11M13.5 8H6" />
    </template>
    <template v-else-if="name === 'trash'">
      <path d="M2.5 4.2H13.5M5.8 4.2V2.8h4.4v1.4M4.2 4.2l.6 8.8a1 1 0 0 0 1 1h4.4a1 1 0 0 0 1-1l.6-8.8" />
    </template>
    <template v-else-if="name === 'reset'">
      <path d="M3.2 8a4.8 4.8 0 1 0 1.4-3.4L3 6.2M3 3v3.2h3.2" />
    </template>
    <template v-else-if="name === 'alert'">
      <path d="M8 2.2L14 13H2L8 2.2Z" />
      <path d="M8 6.5V9.5M8 11.4H8.01" />
    </template>
    <template v-else-if="name === 'terminal'">
      <rect x="2" y="3" width="12" height="10" rx="1.5" />
      <path d="M4.8 6.2L7 8.2L4.8 10.2M8.2 10.2H11.2" />
    </template>
    <template v-else-if="name === 'server'">
      <rect x="2.2" y="2.5" width="11.6" height="4.2" rx="1" />
      <rect x="2.2" y="9.3" width="11.6" height="4.2" rx="1" />
      <path d="M4.8 4.6H4.81M4.8 11.4H4.81" stroke-width="2" />
    </template>
    <template v-else-if="name === 'box'">
      <path d="M8 1.8L13.5 4.8V11.2L8 14.2L2.5 11.2V4.8L8 1.8Z" />
      <path d="M2.5 4.8L8 7.8L13.5 4.8M8 7.8V14.2" />
    </template>
  </svg>
</template>

<style scoped>
.icon {
  flex: none;
  display: inline-block;
  vertical-align: middle;
}
</style>
