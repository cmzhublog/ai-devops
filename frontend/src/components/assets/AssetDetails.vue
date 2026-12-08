<script setup lang="ts">
import AssetCloudAccount from './AssetCloudAccount.vue'
import AssetAddressList from './AssetAddressList.vue'
import { onScopeDispose, shallowRef, watch } from 'vue'
import {
  Alert,
  Descriptions,
  DescriptionsItem,
  Modal,
  Spin,
  Timeline,
  TimelineItem,
} from 'ant-design-vue'
import {
  assetHistory,
  getAsset,
  listRelations,
  type Asset,
  type AssetRelation,
  type AssetRevision,
} from '../../api/cmdb'
const props = defineProps<{ id: string | null; relationsAllowed: boolean }>()
defineEmits<{ close: [] }>()
const asset = shallowRef<Asset | null>(null),
  history = shallowRef<AssetRevision[]>([]),
  relations = shallowRef<AssetRelation[]>([]),
  pending = shallowRef(false),
  error = shallowRef('')
let active: AbortController | undefined
watch(
  () => props.id,
  async (id) => {
    active?.abort()
    asset.value = null
    history.value = []
    relations.value = []
    if (!id) return
    const controller = new AbortController()
    active = controller
    pending.value = true
    error.value = ''
    try {
      const [a, h, r] = await Promise.all([
        getAsset(id, controller.signal),
        assetHistory(id, controller.signal),
        props.relationsAllowed
          ? listRelations(id, controller.signal)
          : Promise.resolve({ items: [] }),
      ])
      if (!controller.signal.aborted) {
        asset.value = a
        history.value = h.items
        relations.value = r.items
      }
    } catch (cause) {
      if (!controller.signal.aborted)
        error.value = cause instanceof Error ? cause.message : '详情加载失败'
    } finally {
      if (!controller.signal.aborted) pending.value = false
    }
  },
)
onScopeDispose(() => active?.abort())
</script>
<template>
  <Modal
    :open="!!id"
    title="资产详情与历史"
    :width="800"
    :footer="null"
    @cancel="$emit('close')"
    ><Spin :spinning="pending"
      ><Alert v-if="error" :message="error" type="error" />
      <template v-if="asset"
        ><Descriptions :column="2" bordered>
          <DescriptionsItem label="名称">{{ asset.name }}</DescriptionsItem>
          <DescriptionsItem label="编码">{{ asset.code }}</DescriptionsItem>
          <DescriptionsItem label="类型">{{
            asset.type_name
          }}</DescriptionsItem>
          <DescriptionsItem label="环境">{{
            asset.environment
          }}</DescriptionsItem>
          <DescriptionsItem label="状态">{{ asset.status }}</DescriptionsItem>
          <DescriptionsItem label="版本">{{ asset.version }}</DescriptionsItem>
          <DescriptionsItem label="云账号" :span="2"
            ><AssetCloudAccount
              :name="asset.cloud_account_name"
              :code="asset.cloud_account_code"
          /></DescriptionsItem>
          <DescriptionsItem label="描述" :span="2">{{
            asset.description || '—'
          }}</DescriptionsItem>
        </Descriptions>
        <h3>IP 信息</h3>
        <Descriptions :column="1" bordered>
          <DescriptionsItem label="内网 IP"
            ><AssetAddressList
              :attributes="asset.attributes"
              :fields="['private_ips']"
          /></DescriptionsItem>
          <DescriptionsItem label="公网 IP"
            ><AssetAddressList
              :attributes="asset.attributes"
              :fields="['public_ips']"
          /></DescriptionsItem>
          <DescriptionsItem label="弹性公网 IP（EIP）"
            ><AssetAddressList
              :attributes="asset.attributes"
              :fields="['eip_addresses']"
          /></DescriptionsItem>
          <DescriptionsItem label="IPv6"
            ><AssetAddressList
              :attributes="asset.attributes"
              :fields="['ipv6_addresses']"
          /></DescriptionsItem>
        </Descriptions>
        <p class="muted">
          未采集到地址显示
          —；已有云资产需重新同步并确认差异后更新。此处为云端观测值，独立于 IPAM
          手工分配记录。
        </p>
        <h3>类型属性</h3>
        <Descriptions :column="1" bordered
          ><DescriptionsItem
            v-for="(value, key) in asset.attributes"
            :key="key"
            :label="String(key)"
            >{{
              typeof value === 'object' ? JSON.stringify(value) : value
            }}</DescriptionsItem
          ></Descriptions
        >
        <h3>公共运维信息</h3>
        <pre class="json-preview">{{
          JSON.stringify(asset.metadata, null, 2)
        }}</pre>
        <h3 v-if="relations.length">关联资产</h3>
        <p v-for="relation in relations" :key="relation.id">
          {{ relation.source_name }} → {{ relation.name }} →
          {{ relation.target_name }}
        </p>
        <h3>最近 100 条变更</h3>
        <Timeline
          ><TimelineItem v-for="revision in history" :key="revision.version"
            ><strong>v{{ revision.version }} · {{ revision.reason }}</strong>
            <p class="muted">
              {{ new Date(revision.created_at).toLocaleString() }} ·
              {{ revision.actor_id }}
            </p>
            <details>
              <summary>查看当时快照</summary>
              <pre class="json-preview">{{
                JSON.stringify(revision.snapshot, null, 2)
              }}</pre>
            </details></TimelineItem
          ></Timeline
        >
      </template></Spin
    ></Modal
  >
</template>
