<script setup lang="ts">
import { computed, shallowRef, watch, type Component } from 'vue'
import { useRoute } from 'vue-router'
import {
  ApartmentOutlined,
  DashboardOutlined,
  DatabaseOutlined,
  DownOutlined,
  NodeIndexOutlined,
  SafetyOutlined,
  TeamOutlined,
} from '@ant-design/icons-vue'
import { navigationPath, visibleNavigation, workbench } from '../navigation'
const props = defineProps<{ capabilities: string[] }>()
const route = useRoute()
const groups = computed(() => visibleNavigation(props.capabilities))
const selectedPath = computed(() => navigationPath(route.path))
const expanded = shallowRef(new Set<string>())
const icons: Record<string, Component> = {
  identity: TeamOutlined,
  assets: DatabaseOutlined,
  workflow: NodeIndexOutlined,
  cloud: ApartmentOutlined,
  system: SafetyOutlined,
}
watch(
  [() => route.path, groups],
  () => {
    const remaining = new Set(
      [...expanded.value].filter((id) =>
        groups.value.some((group) => group.id === id),
      ),
    )
    const active = groups.value.find((group) =>
      group.children.some((entry) => entry.path === selectedPath.value),
    )
    if (active) remaining.add(active.id)
    expanded.value = remaining
  },
  { immediate: true },
)
function toggle(id: string) {
  const next = new Set(expanded.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  expanded.value = next
}
</script>
<template>
  <nav class="workspace-navigation" aria-label="主导航">
    <p class="nav-caption">工作空间</p>
    <RouterLink
      :to="workbench.path"
      :class="['nav-entry', { selected: selectedPath === workbench.path }]"
      :aria-current="selectedPath === workbench.path ? 'page' : undefined"
      ><DashboardOutlined aria-hidden="true" /><span>{{
        workbench.title
      }}</span></RouterLink
    >
    <section
      v-for="group in groups"
      :key="group.id"
      class="nav-group"
      :aria-label="group.title"
    >
      <button
        type="button"
        :class="[
          'nav-group-toggle',
          {
            'has-selected': group.children.some(
              (entry) => entry.path === selectedPath,
            ),
          },
        ]"
        :aria-expanded="expanded.has(group.id)"
        :aria-controls="`navigation-${group.id}`"
        @click="toggle(group.id)"
      >
        <component :is="icons[group.id]" aria-hidden="true" /><span>{{
          group.title
        }}</span
        ><DownOutlined
          aria-hidden="true"
          :class="['nav-group-chevron', { expanded: expanded.has(group.id) }]"
        />
      </button>
      <ul
        v-show="expanded.has(group.id)"
        :id="`navigation-${group.id}`"
        class="nav-children"
      >
        <li v-for="entry in group.children" :key="entry.path">
          <RouterLink
            :to="entry.path"
            :class="[
              'nav-entry',
              'nav-child',
              { selected: selectedPath === entry.path },
            ]"
            :aria-current="selectedPath === entry.path ? 'page' : undefined"
            >{{ entry.title }}</RouterLink
          >
        </li>
      </ul>
    </section>
  </nav>
</template>
